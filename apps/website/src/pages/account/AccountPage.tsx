import { AppButton, AppSurfaceState, PageHeader, SurfaceCard } from "@opentickly/web-ui";
import { type ReactElement, useState } from "react";
import { toast } from "sonner";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { getCountries, getTimezones } from "../../shared/api/public/track/index.ts";
import { unwrapWebApiResult, WebApiError } from "../../shared/api/web-client.ts";
import {
  usePreferencesQuery,
  useUpdatePreferencesMutation,
  useProfileQuery,
  useUpdateProfileMutation,
} from "../../shared/query/web-shell.ts";
import { useSession } from "../../shared/session/session-context.tsx";
import { UserAvatar } from "../../shared/ui/UserAvatar.tsx";
import { PreferenceCard, PreferenceSelect } from "../profile/ProfilePagePrimitives.tsx";
import { TimezonePicker } from "../../shared/ui/TimezonePicker.tsx";
import i18n, {
  languageLabels,
  normalizeSupportedLanguage,
  supportedLanguages,
} from "../../app/i18n.ts";
import { AccountField } from "./AccountField.tsx";
import {
  ChangePasswordSection,
  ResetOnboardingSection,
  AccountActionsSection,
} from "./AccountSecuritySections.tsx";

export function AccountPage(): ReactElement {
  const session = useSession();
  const profileQuery = useProfileQuery();
  const updateProfileMutation = useUpdateProfileMutation();
  const preferencesQuery = usePreferencesQuery();
  const updatePreferencesMutation = useUpdatePreferencesMutation();
  const { t } = useTranslation();

  if (profileQuery.isPending) {
    return (
      <SurfaceCard>
        <AppSurfaceState
          className="border-none bg-transparent text-[var(--track-text-muted)]"
          description={t("account:fetchingAccountDetails")}
          title={t("account:loadingAccount")}
          tone="loading"
        />
      </SurfaceCard>
    );
  }

  if (profileQuery.isError || !profileQuery.data) {
    return (
      <SurfaceCard>
        <AppSurfaceState
          className="border-none bg-transparent"
          description={t("account:couldNotLoadAccount")}
          title={t("account:accountUnavailable")}
          tone="error"
        />
      </SurfaceCard>
    );
  }

  const profile = profileQuery.data;

  return (
    <div className="space-y-4 pb-6" data-testid="account-page">
      <section className="sticky top-0 z-10 bg-[var(--track-surface)]">
        <PageHeader bordered title={t("account:accountSettings")} />
      </section>

      <section className="px-3 pb-10 pt-3 md:flex md:gap-3">
        <div className="w-full space-y-4 md:max-w-[1352px]">
          <PersonalDetailsSection
            avatarImageUrl={profile.image_url ?? session.user.imageUrl}
            email={profile.email ?? ""}
            fullname={profile.fullname ?? ""}
            onSave={(values) =>
              updateProfileMutation.mutateAsync(values).then(() => {
                toast.success(t("account:personalDetailsUpdated"));
              })
            }
          />

          <TimezoneSection
            timezone={profile.timezone ?? "UTC"}
            onSave={(timezone) =>
              updateProfileMutation.mutateAsync({ timezone }).then(() => {
                toast.success(t("account:timezoneUpdated"));
              })
            }
          />

          <CountrySection
            countryId={profile.country_id ?? 0}
            onSave={(country_id) =>
              updateProfileMutation.mutateAsync({ country_id }).then(() => {
                toast.success(t("account:countryUpdated"));
              })
            }
          />

          <LanguageSection
            languageCode={normalizeSupportedLanguage(
              preferencesQuery.data?.language_code ?? i18n.language,
            )}
            onSave={(languageCode) =>
              updatePreferencesMutation
                .mutateAsync({ language_code: languageCode })
                .then(() => {
                  void i18n.changeLanguage(languageCode);
                  toast.success(t("languageUpdated"));
                })
                .catch((err: unknown) =>
                  toast.error(
                    err instanceof WebApiError ? err.userMessage : t("failedToUpdateLanguage"),
                  ),
                )
            }
          />

          <ChangePasswordSection
            hasPassword={session.user.hasPassword}
            onSave={(current_password, password) =>
              updateProfileMutation.mutateAsync({ current_password, password }).then(() => {
                toast.success(t("account:passwordChanged"));
              })
            }
          />

          <ResetOnboardingSection />

          <AccountActionsSection organizationName={session.currentOrganization?.name ?? ""} />
        </div>
      </section>
    </div>
  );
}

function PersonalDetailsSection({
  avatarImageUrl,
  email,
  fullname,
  onSave,
}: {
  avatarImageUrl?: string | null;
  email: string;
  fullname: string;
  onSave: (values: { fullname?: string; email?: string }) => Promise<void>;
}): ReactElement {
  const { t } = useTranslation("account");
  const [editName, setEditName] = useState(fullname);
  const [editEmail, setEditEmail] = useState(email);
  const [saving, setSaving] = useState(false);

  const hasChanges = editName !== fullname || editEmail !== email;

  return (
    <PreferenceCard
      description={t("personalDetailsDescription")}
      title={t("personalDetails")}
      action={
        hasChanges ? (
          <AppButton
            disabled={saving}
            type="button"
            onClick={() => {
              setSaving(true);
              const payload: { fullname?: string; email?: string } = {};
              if (editName !== fullname) payload.fullname = editName;
              if (editEmail !== email) payload.email = editEmail;
              void onSave(payload)
                .catch((err: unknown) =>
                  toast.error(
                    err instanceof WebApiError ? err.userMessage : t("failedToSavePersonalDetails"),
                  ),
                )
                .finally(() => setSaving(false));
            }}
          >
            {t("save")}
          </AppButton>
        ) : undefined
      }
    >
      <div className="flex flex-col items-center gap-4 px-5 py-5 md:flex-row md:items-start">
        <UserAvatar
          className="size-[80px] shrink-0 rounded-full bg-[var(--track-surface)] md:size-[100px]"
          imageUrl={avatarImageUrl ?? undefined}
          name={fullname || "U"}
          textClassName="text-2xl font-semibold md:text-3xl"
        />
        <div className="w-full space-y-4 md:flex-1">
          <AccountField label={t("fullName")}>
            <input
              className="h-[39px] w-full rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-[10px] text-[14px] font-medium text-[var(--track-text)] outline-none md:max-w-[300px]"
              value={editName}
              onChange={(e) => setEditName(e.target.value)}
            />
          </AccountField>
          <AccountField label={t("emailLabel")}>
            <div className="flex items-center gap-3">
              <input
                className="h-[39px] w-full rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-[10px] text-[14px] font-medium text-[var(--track-text)] outline-none md:max-w-[300px]"
                value={editEmail}
                onChange={(e) => setEditEmail(e.target.value)}
                type="email"
              />
            </div>
          </AccountField>
        </div>
      </div>
    </PreferenceCard>
  );
}

function TimezoneSection({
  onSave,
  timezone,
}: {
  onSave: (timezone: string) => Promise<void>;
  timezone: string;
}): ReactElement {
  const { t } = useTranslation("account");
  const timezonesQuery = useQuery({
    queryFn: () => unwrapWebApiResult(getTimezones()),
    queryKey: ["timezones"],
    staleTime: Infinity,
  });

  const timezones = (timezonesQuery.data ?? [timezone]).map((tz) =>
    typeof tz === "string" ? tz : (tz as { name: string }).name,
  );

  return (
    <PreferenceCard title={t("timePreferences")}>
      <div className="px-5 py-5">
        <label className="block text-[11px] font-semibold uppercase leading-[11px] text-[var(--track-text-soft)]">
          {t("timezone")}
        </label>
        <div className="mt-[10px] w-full md:w-[260px]">
          <TimezonePicker
            onChange={(value) => {
              void onSave(value).catch((err: unknown) =>
                toast.error(
                  err instanceof WebApiError ? err.userMessage : t("failedToUpdateTimezone"),
                ),
              );
            }}
            searchPlaceholder={t("searchTimezonePlaceholder")}
            testId="timezone-select"
            timezones={timezones}
            value={timezone}
          />
        </div>
      </div>
    </PreferenceCard>
  );
}

function CountrySection({
  countryId,
  onSave,
}: {
  countryId: number;
  onSave: (countryId: number) => Promise<void>;
}): ReactElement {
  const { t } = useTranslation("account");
  const countriesQuery = useQuery({
    queryFn: () => unwrapWebApiResult(getCountries()),
    queryKey: ["countries"],
    staleTime: Infinity,
  });

  const options = (countriesQuery.data ?? []).map((c) => ({
    label: c.name ?? `Country ${c.id}`,
    value: String(c.id ?? 0),
  }));

  return (
    <PreferenceCard title={t("country")}>
      <div className="px-5 py-5">
        <PreferenceSelect
          label={t("country")}
          onChange={(value) => {
            void onSave(Number(value)).catch((err: unknown) =>
              toast.error(
                err instanceof WebApiError ? err.userMessage : t("failedToUpdateCountry"),
              ),
            );
          }}
          options={[{ label: t("notSet"), value: "0" }, ...options]}
          value={String(countryId)}
        />
      </div>
    </PreferenceCard>
  );
}

function LanguageSection({
  languageCode,
  onSave,
}: {
  languageCode: string;
  onSave: (languageCode: string) => void;
}): ReactElement {
  const { t } = useTranslation("account");
  const options = supportedLanguages.map((code) => ({
    label: languageLabels[code],
    value: code,
  }));

  return (
    <PreferenceCard title={t("language")}>
      <div className="px-5 py-5">
        <PreferenceSelect
          label={t("language")}
          onChange={onSave}
          options={options}
          value={languageCode}
        />
      </div>
    </PreferenceCard>
  );
}
