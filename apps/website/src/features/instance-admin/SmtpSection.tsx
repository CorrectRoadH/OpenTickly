import { SurfaceCard } from "@opentickly/web-ui";
import { Eye, EyeOff } from "lucide-react";
import { type ReactElement, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { useSendTestEmailMutation } from "../../shared/query/instance-admin.ts";
import type { TestEmailResult } from "../../shared/api/admin-client.ts";
import { WebApiError } from "../../shared/api/web-client.ts";

const testEmailFailureKeys: Record<TestEmailResult["code"], string> = {
  sent: "toast:testEmailSent",
  not_configured: "toast:testEmailNotConfigured",
  connect_failed: "toast:testEmailConnectFailed",
  tls_failed: "toast:testEmailTlsFailed",
  auth_failed: "toast:testEmailAuthFailed",
  recipient_rejected: "toast:testEmailRecipientRejected",
  timeout: "toast:testEmailTimeout",
  unknown: "toast:failedToSendTestEmail",
};

function testEmailFailureKey(code: TestEmailResult["code"]): string {
  return testEmailFailureKeys[code] ?? "toast:failedToSendTestEmail";
}

export function SmtpSection({
  configured,
  senderEmail,
  senderName,
  smtpHost,
  smtpPassword,
  smtpPort,
  smtpUsername,
  onSave,
  saving,
}: {
  configured: boolean;
  senderEmail: string;
  senderName: string;
  smtpHost: string;
  smtpPassword: string;
  smtpPort: number;
  smtpUsername: string;
  onSave: (values: Record<string, unknown>) => void;
  saving: boolean;
}): ReactElement {
  const { t } = useTranslation();
  const [email, setEmail] = useState(senderEmail);
  const [name, setName] = useState(senderName);
  const [host, setHost] = useState(smtpHost);
  const [port, setPort] = useState(String(smtpPort));
  const [username, setUsername] = useState(smtpUsername);
  const [password, setPassword] = useState(smtpPassword);
  const [testTo, setTestTo] = useState("");
  const testMutation = useSendTestEmailMutation();

  return (
    <SurfaceCard>
      <div className="p-5">
        <h3 className="mb-1 text-[14px] font-semibold text-[var(--track-text)]">
          {t("instanceAdmin:emailSmtp")}
        </h3>
        <p className="mb-4 text-[12px] text-[var(--track-text-muted)]">
          {t("instanceAdmin:emailSmtpDescription")}
          {configured ? t("instanceAdmin:smtpConfigured") : t("instanceAdmin:smtpNotConfigured")}
        </p>
        <div className="grid grid-cols-2 gap-3">
          <ConfigField label={t("instanceAdmin:senderName")} onChange={setName} value={name} />
          <ConfigField
            label={t("instanceAdmin:senderEmail")}
            onChange={setEmail}
            type="email"
            value={email}
          />
          <ConfigField
            label={t("instanceAdmin:smtpHost")}
            onChange={setHost}
            placeholder="smtp.example.com"
            value={host}
          />
          <ConfigField
            label={t("instanceAdmin:smtpPort")}
            onChange={setPort}
            type="number"
            value={port}
          />
          <ConfigField
            label={t("instanceAdmin:smtpUsername")}
            onChange={setUsername}
            value={username}
          />
          <SecretField
            label={t("instanceAdmin:smtpPassword")}
            onChange={setPassword}
            value={password}
          />
        </div>
        <div className="mt-4 flex items-center gap-3">
          <button
            className="rounded-[8px] bg-[var(--track-accent)] px-4 py-2 text-[14px] font-medium text-white disabled:opacity-50"
            disabled={saving}
            onClick={() =>
              onSave({
                sender_name: name,
                sender_email: email,
                smtp_host: host,
                smtp_port: parseInt(port, 10),
                smtp_username: username,
                smtp_password: password,
              })
            }
            type="button"
          >
            {t("instanceAdmin:saveEmailSettings")}
          </button>
        </div>

        {configured ? (
          <div className="mt-5 border-t border-[var(--track-border)] pt-4">
            <h4 className="mb-2 text-[14px] font-medium text-[var(--track-text)]">
              {t("instanceAdmin:sendTestEmail")}
            </h4>
            <div className="flex items-center gap-3">
              <input
                className="flex-1 rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-3 py-2 text-[14px] text-[var(--track-text)] placeholder:text-[var(--track-text-muted)] focus:border-[var(--track-accent)] focus:outline-none"
                onChange={(e) => setTestTo(e.target.value)}
                placeholder={t("instanceAdmin:recipientEmail")}
                type="email"
                value={testTo}
              />
              <button
                className="rounded-[8px] border border-[var(--track-border)] px-4 py-2 text-[14px] font-medium text-[var(--track-text)] hover:bg-[var(--track-surface-hover)] disabled:opacity-50"
                disabled={!testTo || testMutation.isPending}
                onClick={() => {
                  testMutation.mutate(testTo, {
                    onSuccess: (result) => {
                      if (result.success) {
                        toast.success(t("toast:testEmailSent"));
                        return;
                      }
                      // The raw SMTP error is diagnostic detail, not a message
                      // for an admin — show the localised reason instead.
                      toast.error(t(testEmailFailureKey(result.code)), {
                        description: result.message,
                      });
                    },
                    onError: (err) => {
                      const fallback = t("toast:failedToSendTestEmail");
                      if (err instanceof WebApiError) {
                        toast.error(err.userMessage);
                        return;
                      }
                      const detail = err instanceof Error ? err.message : "";
                      toast.error(detail ? `${fallback}: ${detail}` : fallback);
                    },
                  });
                }}
                type="button"
              >
                {testMutation.isPending ? t("instanceAdmin:sending") : t("instanceAdmin:sendTest")}
              </button>
            </div>
          </div>
        ) : null}
      </div>
    </SurfaceCard>
  );
}

function ConfigField({
  label,
  value,
  onChange,
  type = "text",
  placeholder,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  type?: string;
  placeholder?: string;
}): ReactElement {
  return (
    <label className="flex flex-col gap-1">
      <span className="text-[12px] font-medium text-[var(--track-text-muted)]">{label}</span>
      <input
        className="rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-3 py-2 text-[14px] text-[var(--track-text)] placeholder:text-[var(--track-text-muted)] focus:border-[var(--track-accent)] focus:outline-none"
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        type={type}
        value={value}
      />
    </label>
  );
}

function SecretField({
  label,
  value,
  onChange,
  placeholder,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
}): ReactElement {
  const [visible, setVisible] = useState(false);
  const { t } = useTranslation();
  return (
    <label className="flex flex-col gap-1">
      <span className="text-[12px] font-medium text-[var(--track-text-muted)]">{label}</span>
      <div className="relative">
        <input
          className="w-full rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-3 py-2 pr-10 text-[14px] text-[var(--track-text)] placeholder:text-[var(--track-text-muted)] focus:border-[var(--track-accent)] focus:outline-none"
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          type={visible ? "text" : "password"}
          value={value}
        />
        <button
          aria-label={visible ? t("instanceAdmin:hideSecret") : t("instanceAdmin:showSecret")}
          className="absolute top-1/2 right-2 flex h-7 w-7 -translate-y-1/2 items-center justify-center rounded-[6px] text-[var(--track-text-muted)] hover:bg-[var(--track-surface-hover)] hover:text-[var(--track-text)]"
          onClick={() => setVisible((v) => !v)}
          tabIndex={-1}
          type="button"
        >
          {visible ? <EyeOff size={16} /> : <Eye size={16} />}
        </button>
      </div>
    </label>
  );
}
