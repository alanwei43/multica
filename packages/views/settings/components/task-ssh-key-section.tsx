"use client";

import { useEffect, useState } from "react";
import { api, ApiError } from "@multica/core/api";
import { Button } from "@multica/ui/components/ui/button";
import { useT } from "../../i18n";
import { SettingsCard, SettingsSection } from "./settings-layout";

type KeyState = Awaited<ReturnType<typeof api.getMyTaskSshKey>>;

export function TaskSshKeySection() {
  const { t } = useT("settings");
  const [data, setData] = useState<KeyState | null>(null);
  const [hidden, setHidden] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const [copied, setCopied] = useState(false);
  const [loadAttempt, setLoadAttempt] = useState(0);

  useEffect(() => {
    let active = true;
    api
      .getMyTaskSshKey()
      .then((value) => {
        if (active) setData(value);
      })
      .catch((err: unknown) => {
        if (!active) return;
        if (err instanceof ApiError && (err.status === 404 || err.status === 403)) {
          setHidden(true);
        } else {
          setError(true);
        }
      });
    return () => {
      active = false;
    };
  }, [loadAttempt]);

  async function generate() {
    if (busy) return;
    setBusy(true);
    setError(false);
    try {
      setData(await api.generateMyTaskSshKey());
    } catch {
      setError(true);
    } finally {
      setBusy(false);
    }
  }

  async function copyKey() {
    if (!data?.key) return;
    setError(false);
    try {
      await navigator.clipboard.writeText(data.key.public_key);
      setCopied(true);
    } catch {
      setError(true);
    }
  }

  if (hidden || (!data && !error)) return null;
  return (
    <SettingsSection
      anchor="task-ssh-key"
      scope="account"
      title={t(($) => $.task_ssh_key.title)}
      description={t(($) => $.task_ssh_key.description)}
    >
      <SettingsCard>
        <div className="min-w-0 space-y-3 p-4">
          {data?.key ? (
            <>
              <textarea
                aria-label={t(($) => $.task_ssh_key.public_key)}
                className="w-full rounded border p-2 font-mono text-xs"
                readOnly
                value={data.key.public_key}
              />
              <p className="break-all font-mono text-xs">{data.key.fingerprint}</p>
              <Button type="button" variant="outline" onClick={() => void copyKey()}>
                {copied ? t(($) => $.task_ssh_key.copied) : t(($) => $.task_ssh_key.copy)}
              </Button>
            </>
          ) : data ? (
            <Button type="button" disabled={busy} onClick={() => void generate()}>
              {busy ? t(($) => $.task_ssh_key.generating) : t(($) => $.task_ssh_key.generate)}
            </Button>
          ) : (
            <Button
              type="button"
              variant="outline"
              onClick={() => {
                setError(false);
                setLoadAttempt((n) => n + 1);
              }}
            >
              {t(($) => $.task_ssh_key.retry)}
            </Button>
          )}
          {error && <p role="alert" className="text-sm text-destructive">{t(($) => $.task_ssh_key.error)}</p>}
        </div>
      </SettingsCard>
    </SettingsSection>
  );
}
