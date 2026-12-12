package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

// Amazon Bedrock Converse client using only the standard library, so the
// offline LOQ build needs no new module. Credentials, in order:
//  1. AWS_BEARER_TOKEN_BEDROCK (a Bedrock API key, sent as a bearer token)
//  2. AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY / AWS_SESSION_TOKEN
//  3. ECS or App Runner container credentials
//  4. EC2 instance profile (IMDSv2)
//
// Prefer 3 or 4 on AWS: no long-lived secret is stored on the server.

type awsCredentials struct{ Key, Secret, Token string }

var (
	bedrockHost  = func(region string) string { return "https://bedrock-runtime." + region + ".amazonaws.com" }
	imdsEndpoint = "http://169.254.169.254"
	ecsEndpoint  = "http://169.254.170.2"
)

func awsRegion() string {
	for _, name := range []string{"AWS_REGION", "AWS_DEFAULT_REGION"} {
		if value := os.Getenv(name); value != "" {
			return value
		}
	}
	return "us-east-1"
}

func fetchJSON(ctx context.Context, method, url string, headers map[string]string, into any) error {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return err
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != 200 {
		return fmt.Errorf("credential endpoint returned %d", resp.StatusCode)
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(raw, into)
}

func loadCredentials(ctx context.Context) (awsCredentials, error) {
	if os.Getenv("AWS_ACCESS_KEY_ID") != "" && os.Getenv("AWS_SECRET_ACCESS_KEY") != "" {
		return awsCredentials{os.Getenv("AWS_ACCESS_KEY_ID"), os.Getenv("AWS_SECRET_ACCESS_KEY"), os.Getenv("AWS_SESSION_TOKEN")}, nil
	}
	type response struct{ AccessKeyId, SecretAccessKey, Token string }
	var r response
	if rel := os.Getenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI"); rel != "" {
		if err := fetchJSON(ctx, "GET", ecsEndpoint+rel, nil, &r); err == nil && r.AccessKeyId != "" {
			return awsCredentials{r.AccessKeyId, r.SecretAccessKey, r.Token}, nil
		}
	}
	// IMDSv2: fetch a session token, then the instance role name, then its keys.
	req, _ := http.NewRequestWithContext(ctx, "PUT", imdsEndpoint+"/latest/api/token", nil)
	req.Header.Set("X-aws-ec2-metadata-token-ttl-seconds", "60")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return awsCredentials{}, errors.New("no AWS credentials found")
	}
	tokenBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return awsCredentials{}, errors.New("no AWS credentials found")
	}
	auth := map[string]string{"X-aws-ec2-metadata-token": string(tokenBytes)}
	roleReq, _ := http.NewRequestWithContext(ctx, "GET", imdsEndpoint+"/latest/meta-data/iam/security-credentials/", nil)
	roleReq.Header.Set("X-aws-ec2-metadata-token", string(tokenBytes))
	roleResp, err := http.DefaultClient.Do(roleReq)
	if err != nil {
		return awsCredentials{}, err
	}
	role, _ := io.ReadAll(io.LimitReader(roleResp.Body, 1024))
	roleResp.Body.Close()
	name := strings.TrimSpace(strings.Split(string(role), "\n")[0])
	if roleResp.StatusCode != 200 || name == "" {
		return awsCredentials{}, errors.New("no instance role attached")
	}
	if err := fetchJSON(ctx, "GET", imdsEndpoint+"/latest/meta-data/iam/security-credentials/"+name, auth, &r); err != nil || r.AccessKeyId == "" {
		return awsCredentials{}, errors.New("could not read instance role credentials")
	}
	return awsCredentials{r.AccessKeyId, r.SecretAccessKey, r.Token}, nil
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// signV4 signs req (whose body is payload) in place. canonicalPath is the path
// already encoded for the canonical request (non-S3 services encode twice).
func signV4(req *http.Request, payload []byte, creds awsCredentials, region, service string, now time.Time, canonicalPath string) {
	stamp := now.UTC().Format("20060102T150405Z")
	day := stamp[:8]
	req.Header.Set("X-Amz-Date", stamp)
	if creds.Token != "" {
		req.Header.Set("X-Amz-Security-Token", creds.Token)
	}
	headers := map[string]string{"host": req.URL.Host, "x-amz-date": stamp}
	if creds.Token != "" {
		headers["x-amz-security-token"] = creds.Token
	}
	if req.Header.Get("Content-Type") != "" {
		headers["content-type"] = req.Header.Get("Content-Type")
	}
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	var canonicalHeaders strings.Builder
	for _, name := range names {
		canonicalHeaders.WriteString(name + ":" + strings.TrimSpace(headers[name]) + "\n")
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{req.Method, canonicalPath, req.URL.RawQuery, canonicalHeaders.String(), signed, sha256Hex(payload)}, "\n")
	scope := day + "/" + region + "/" + service + "/aws4_request"
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + sha256Hex([]byte(canonical))
	key := hmacSHA256([]byte("AWS4"+creds.Secret), day)
	key = hmacSHA256(key, region)
	key = hmacSHA256(key, service)
	key = hmacSHA256(key, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(key, toSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+creds.Key+"/"+scope+", SignedHeaders="+signed+", Signature="+signature)
}

// bedrockComplete sends one user message to the Converse API and returns the
// model's text. modelID may be a model ID or an inference profile ID.
func bedrockComplete(ctx context.Context, modelID, system, user string) (string, error) {
	region := awsRegion()
	body, _ := json.Marshal(map[string]any{
		"system":          []map[string]string{{"text": system}},
		"messages":        []map[string]any{{"role": "user", "content": []map[string]string{{"text": user}}}},
		"inferenceConfig": map[string]any{"maxTokens": 400, "temperature": 0.2},
	})
	path := "/model/" + strings.ReplaceAll(modelID, ":", "%3A") + "/converse"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bedrockHost(region)+path, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if token := os.Getenv("AWS_BEARER_TOKEN_BEDROCK"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		creds, err := loadCredentials(ctx)
		if err != nil {
			return "", err
		}
		signV4(req, body, creds, region, "bedrock", time.Now(), strings.ReplaceAll(path, "%", "%25"))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil || resp.StatusCode != 200 {
		return "", io.ErrUnexpectedEOF
	}
	var out struct {
		Output struct {
			Message struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
		} `json:"output"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Output.Message.Content) == 0 {
		return "", io.ErrUnexpectedEOF
	}
	return out.Output.Message.Content[0].Text, nil
}
