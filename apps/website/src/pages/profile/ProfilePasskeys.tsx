import { AppButton, AppInlineNotice, AppInput, SurfaceCard } from "@opentickly/web-ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactElement, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import {
  beginWebPasskeyRegistration,
  deleteWebPasskey,
  finishWebPasskeyRegistration,
  listWebPasskeys,
  renameWebPasskey,
  type PasskeySummary,
} from "../../shared/api/web/index.ts";
import { unwrapWebApiResult, WebApiError } from "../../shared/api/web-client.ts";
import {
  createPasskeyCredential,
  isWebAuthnCancelledError,
  isWebAuthnSupported,
} from "../../shared/lib/webauthn.ts";

const passkeysQueryKey = ["web-passkeys"] as const;

export function ProfilePasskeys(): ReactElement {
  const { t } = useTranslation("profile");
  const browserSupported = isWebAuthnSupported();
  const passkeysQuery = useQuery({
    queryKey: passkeysQueryKey,
    queryFn: () => unwrapWebApiResult(listWebPasskeys()),
  });

  return (
    <SurfaceCard>
      <section className="space-y-3 p-5" data-testid="profile-passkeys">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="space-y-1">
            <h3 className="text-sm font-semibold">{t("passkeys.title")}</h3>
            <p className="text-xs text-[var(--track-text-muted)]">{t("passkeys.description")}</p>
          </div>
          {passkeysQuery.data?.available && browserSupported ? <AddPasskeyAction /> : null}
        </div>

        {passkeysQuery.isPending ? <p role="status">{t("passkeys.loading")}</p> : null}
        {passkeysQuery.isError ? (
          <AppInlineNotice tone="error">{t("passkeys.loadFailed")}</AppInlineNotice>
        ) : null}

        {passkeysQuery.data && !passkeysQuery.data.available ? (
          <p className="rounded-md bg-[var(--track-surface-muted)] p-3 text-sm">
            {t("passkeys.unavailable")}
          </p>
        ) : null}

        {passkeysQuery.data?.available && !browserSupported ? (
          <p className="rounded-md bg-[var(--track-surface-muted)] p-3 text-sm">
            {t("passkeys.unsupportedBrowser")}
          </p>
        ) : null}

        {passkeysQuery.data ? (
          passkeysQuery.data.passkeys.length === 0 ? (
            <p className="text-xs text-[var(--track-text-muted)]">{t("passkeys.empty")}</p>
          ) : (
            <ul className="divide-y divide-[var(--track-border)] rounded-[8px] border border-[var(--track-border)]">
              {passkeysQuery.data.passkeys.map((passkey) => (
                <PasskeyRow key={passkey.id} passkey={passkey} />
              ))}
            </ul>
          )
        ) : null}
      </section>
    </SurfaceCard>
  );
}

function AddPasskeyAction(): ReactElement {
  const { t } = useTranslation("profile");
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function handleAdd(event: FormEvent) {
    event.preventDefault();
    if (pending) return;
    setError(null);
    setPending(true);
    try {
      const begin = await unwrapWebApiResult(beginWebPasskeyRegistration());
      const credential = await createPasskeyCredential(begin.options);
      await unwrapWebApiResult(
        finishWebPasskeyRegistration({
          body: {
            challenge_token: begin.challenge_token,
            credential,
            ...(name.trim() ? { name: name.trim() } : {}),
          },
        }),
      );
      await queryClient.invalidateQueries({ queryKey: passkeysQueryKey });
      toast.success(t("passkeys.added"));
      setName("");
      setOpen(false);
    } catch (err) {
      if (isWebAuthnCancelledError(err)) {
        setError(t("passkeys.cancelled"));
      } else if (err instanceof WebApiError) {
        setError(err.userMessage || t("passkeys.actionFailed"));
      } else {
        setError(t("passkeys.actionFailed"));
      }
    } finally {
      setPending(false);
    }
  }

  if (!open) {
    return (
      <AppButton onClick={() => setOpen(true)} size="sm" type="button">
        {t("passkeys.add")}
      </AppButton>
    );
  }

  return (
    <form
      className="flex w-full flex-col gap-2 rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface-muted)] p-3"
      data-testid="passkey-add-form"
      onSubmit={(event) => {
        void handleAdd(event);
      }}
    >
      <label className="text-xs font-medium text-[var(--track-text)]" htmlFor="passkey-name-input">
        {t("passkeys.nameLabel")}
      </label>
      <div className="flex flex-wrap items-center gap-2">
        <AppInput
          aria-label={t("passkeys.nameLabel")}
          className="h-9 max-w-[280px] flex-1"
          id="passkey-name-input"
          maxLength={100}
          onChange={(event) => setName(event.target.value)}
          placeholder={t("passkeys.namePlaceholder")}
          value={name}
        />
        <AppButton disabled={pending} size="sm" type="submit">
          {pending ? t("passkeys.adding") : t("passkeys.register")}
        </AppButton>
        <AppButton
          disabled={pending}
          onClick={() => {
            setOpen(false);
            setError(null);
            setName("");
          }}
          size="sm"
          type="button"
          variant="secondary"
        >
          {t("passkeys.cancel")}
        </AppButton>
      </div>
      {error ? <AppInlineNotice tone="error">{error}</AppInlineNotice> : null}
    </form>
  );
}

function PasskeyRow({ passkey }: { passkey: PasskeySummary }): ReactElement {
  const { t, i18n } = useTranslation("profile");
  const queryClient = useQueryClient();
  const [renaming, setRenaming] = useState(false);
  const [draftName, setDraftName] = useState(passkey.name);
  const [confirmingDelete, setConfirmingDelete] = useState(false);

  const renameMutation = useMutation({
    mutationFn: (nextName: string) =>
      unwrapWebApiResult(
        renameWebPasskey({
          body: { name: nextName },
          path: { passkey_id: passkey.id },
        }),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: passkeysQueryKey });
      toast.success(t("passkeys.renamed"));
      setRenaming(false);
    },
    onError: (err) => {
      toast.error(err instanceof WebApiError ? err.userMessage : t("passkeys.actionFailed"));
    },
  });

  const deleteMutation = useMutation({
    mutationFn: () => unwrapWebApiResult(deleteWebPasskey({ path: { passkey_id: passkey.id } })),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: passkeysQueryKey });
      toast.success(t("passkeys.deleted"));
    },
    onError: (err) => {
      toast.error(err instanceof WebApiError ? err.userMessage : t("passkeys.actionFailed"));
    },
  });

  const formatDate = (iso: string) =>
    new Intl.DateTimeFormat(i18n.language, { dateStyle: "medium" }).format(new Date(iso));

  return (
    <li
      className="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
      data-testid="passkey-item"
    >
      <div className="min-w-0 flex-1 space-y-1">
        {renaming ? (
          <form
            className="flex flex-wrap items-center gap-2"
            onSubmit={(event) => {
              event.preventDefault();
              const trimmed = draftName.trim();
              if (!trimmed) return;
              renameMutation.mutate(trimmed);
            }}
          >
            <AppInput
              aria-label={t("passkeys.nameLabel")}
              className="h-8 max-w-[240px]"
              maxLength={100}
              onChange={(event) => setDraftName(event.target.value)}
              value={draftName}
            />
            <AppButton
              disabled={renameMutation.isPending || !draftName.trim()}
              size="sm"
              type="submit"
            >
              {t("passkeys.save")}
            </AppButton>
            <AppButton
              disabled={renameMutation.isPending}
              onClick={() => {
                setRenaming(false);
                setDraftName(passkey.name);
              }}
              size="sm"
              type="button"
              variant="secondary"
            >
              {t("passkeys.cancel")}
            </AppButton>
          </form>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            <span className="truncate text-sm font-medium">{passkey.name}</span>
            {passkey.backup_state ? (
              <span className="rounded bg-[var(--track-accent-soft)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--track-accent-text)]">
                {t("passkeys.synced")}
              </span>
            ) : null}
          </div>
        )}
        <p className="text-xs text-[var(--track-text-muted)]">
          {t("passkeys.createdAt", { date: formatDate(passkey.created_at) })} ·{" "}
          {passkey.last_used_at
            ? t("passkeys.lastUsedAt", { date: formatDate(passkey.last_used_at) })
            : t("passkeys.neverUsed")}
        </p>
      </div>

      {!renaming ? (
        confirmingDelete ? (
          <div className="flex items-center gap-2">
            <AppButton
              danger
              disabled={deleteMutation.isPending}
              onClick={() => deleteMutation.mutate()}
              size="sm"
              type="button"
            >
              {t("passkeys.confirmDelete")}
            </AppButton>
            <AppButton
              disabled={deleteMutation.isPending}
              onClick={() => setConfirmingDelete(false)}
              size="sm"
              type="button"
              variant="secondary"
            >
              {t("passkeys.cancel")}
            </AppButton>
          </div>
        ) : (
          <div className="flex items-center gap-2">
            <AppButton
              onClick={() => {
                setDraftName(passkey.name);
                setRenaming(true);
              }}
              size="sm"
              type="button"
              variant="secondary"
            >
              {t("passkeys.rename")}
            </AppButton>
            <AppButton
              onClick={() => setConfirmingDelete(true)}
              size="sm"
              type="button"
              variant="secondary"
            >
              {t("passkeys.delete")}
            </AppButton>
          </div>
        )
      ) : null}
    </li>
  );
}
