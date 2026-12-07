# Research methods and web scraping tools

## Collection performed

On 7 December 2026, built-in web search and page extraction were used for hospital safety, pharmacy and inventory, waste, patient access, handoffs, discharge, equipment, interoperability, open-source systems and organizer rules. Sources were selected for relevance and authority, not sampled randomly. No private hospital systems, patient accounts or patient databases were accessed.

Agent Reach 1.6.1 was installed in an isolated Python environment on the participant-authorized LOQ host. No project dependencies were installed on the Mac. The installation came from the official GitHub repository archive; this was a moving main-branch download, not a pinned reproducible build. No Agent Reach setup, social-login channel or credential-import command was run.

Commands executed on LOQ:

```text
agent-reach version
agent-reach web search "hospital pharmacy inventory stockout expiry patient portal problems"
agent-reach web read https://www.who.int/news-room/fact-sheets/detail/health-care-waste
```

The version check returned 1.6.1. The public-page read returned `ok: true`, with backend `jina`, and the WHO page text. Search returned pharmacy resources, including a GS1 hospital operations presentation, the Farmastock study, an EHMA guide and a pharmacy trade-publication article. The Farmastock paper was then opened directly for verification. The search and page-read responses are intermediate collection files on LOQ, not redistributed full-text deliverables. See `collection-log.json` for the compact recorded status and source leads. This was targeted public-web extraction, not a mass scrape of the internet.

An initial `agent-reach web --help` returned BAD_INPUT because the channel expects an action; subsequent documented `web search` and `web read` calls ran. No claim is made that all Agent Reach channels were tested.

## Tool comparison

### Agent Reach

The upstream documentation describes a CLI for public web and several social/content platforms, with channel-specific dependencies and login requirements. It is useful for mixed-source discovery, but is not a guarantee of full platform access or verified evidence. Used here for public web only. [Official repository](https://github.com/Panniantong/Agent-Reach).

### Firecrawl

The documentation describes URL extraction into Markdown/HTML, site crawling and interaction capabilities. Consider it for a managed extraction pipeline when the operational cost and terms fit. Not installed or benchmarked here; no paid API calls were made. [Official documentation](https://docs.firecrawl.dev/introduction).

### Crawl4AI

The documentation describes Markdown output, CSS/XPath or model-assisted structured extraction and crawling controls. It is a candidate for a self-managed research collector on LOQ. Browser runtime and maintenance add work; not installed or benchmarked here. [Official documentation](https://docs.crawl4ai.com/).

### Apify

Apify provides a platform for scraper/automation programs called Actors, with programmatic execution and data handling. It is a candidate when an existing Actor fits a specific source. Check each Actor's behavior, owner, pricing and terms; the platform's existence does not validate its output. Not used for extraction here. [Official documentation](https://docs.apify.com/).

For this discovery task, Agent Reach plus authoritative web sources was sufficient. For a repeatable collector, evaluate a small fixed source set before selecting a larger platform. No performance, accuracy, price or reliability ranking was established.

## Evidence rules

- A source establishes only the claim actually linked to it. Product documentation establishes advertised capability, not independent hospital outcomes.
- The catalogue separates proposed requirements from observed evidence. A general workflow reference does not validate every row as a widespread complaint.
- Search results and crawler summaries are leads. Verify material claims in the original source, retain the date and geography, and record access limits.
- Do not infer prevalence from Reddit, reviews, news volume or search rankings. This research did not create a representative complaint dataset.
- Preserve source URLs and concise original paraphrases. Do not publish scraped personal information or full copyrighted source bodies.
- Public availability is not permission to republish records or bypass access controls. Respect source terms, robots policies and rate limits in future automated collection.

## Access limitations

The official submission form could not be retrieved through the web tool; its fields in the memory document are attributed to the earlier saved verification. Some PMC, NHS and BMJ links returned a challenge page or an extraction error. The Farmastock paper was successfully opened directly; some other reviews were available only through indexed summaries. The GS1 presentation was discovered through Agent Reach, but direct web-tool retrieval failed, so no numerical outcome from it is used. No access restriction was bypassed.

## Repeating the research

Use the following topics as separate search families: patient identity; scheduling and flow; handoffs; medication ordering and dispensing; hospital procurement; inventory expiry and stockouts; laboratory follow-up; discharge; waste custody; infection prevention; equipment maintenance; patient portal usability; caregiver access; interoperability; security and downtime.

For each finding record title, publisher, URL, publication date if available, retrieval date, jurisdiction, study type, relevant claim, limitation, related workflow and confidence. De-duplicate reports of the same underlying study. Record rejected sources and conflicting findings. Refresh implementation guides, rules and software docs before development and submission.
