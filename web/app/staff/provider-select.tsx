import { useT } from "../i18n";
import { useId } from "react";
import { useResource } from "../front-desk/api";
import { services, type Service } from "../front-desk/model";

export function ProviderSelect({ date, label, value, onChange, disabled }: {
  date: string;
  label: string;
  value: string;
  onChange: (value: string) => void;
  disabled: boolean;
}) {
  const { t } = useT();
  const id = useId();
  const choices = useResource<{ provider: string; service: Service }[]>(date ? "scheduling-providers?date=" + date : null, 0);
  const providers = new Map<string, string[]>();
  for (const { provider, service } of choices.data ?? []) {
    providers.set(provider, [...(providers.get(provider) ?? []), services[service] ?? service]);
  }
  return <div className="field">
    <label htmlFor={id}>{label}</label>
    <select id={id} value={value} onChange={(event) => onChange(event.target.value)} disabled={disabled || !providers.size}>
      <option value="">{!date ? t("Choose a date first") : choices.loading ? t("Loading providers…") : t("Choose a provider")}</option>
      {[...providers].map(([id, names]) => <option key={id} value={id}>{names.map((name) => t(name)).join(" / ")}{id in services ? "" : ` · ${id}`}</option>)}
    </select>
    {choices.error && <span role="alert">{t("Providers could not load. Check the date and try again.")}</span>}
  </div>;
}
