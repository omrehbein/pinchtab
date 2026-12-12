import type { Dispatch, SetStateAction } from "react";
import { useEffect, useMemo, useState } from "react";
import * as api from "../../services/api";
import { useAppStore } from "../../stores/useAppStore";
import type {
  BackendConfig,
  BackendConfigState,
  DashboardServerInfo,
  LocalDashboardSettings,
} from "../../types";
import { deepEqual } from "./deepEqual";
import { backendSaveNotice, type UpdateBackendSection } from "./settingsShared";

export interface UseSettingsControllerResult {
  serverInfo: DashboardServerInfo | null;
  localSettings: LocalDashboardSettings;
  setLocalSettings: Dispatch<SetStateAction<LocalDashboardSettings>>;
  backendState: BackendConfigState | null;
  backendConfig: BackendConfig | null;
  loading: boolean;
  saving: boolean;
  error: string;
  notice: string;
  hasChanges: boolean;
  restartRequired: boolean;
  restartReasons: string[];
  sensitiveEndpointsEnabled: boolean;
  idpiEnabled: boolean;
  idpiWildcard: boolean;
  idpiDomainsConfigured: boolean;
  attachWildcard: boolean;
  updateBackendSection: UpdateBackendSection;
  handleReset: () => void;
  handleSave: () => Promise<void>;
}

export function useSettingsController(): UseSettingsControllerResult {
  const { settings, setSettings, serverInfo, setServerInfo } = useAppStore();
  const [localSettings, setLocalSettings] =
    useState<LocalDashboardSettings>(settings);
  const [backendState, setBackendState] = useState<BackendConfigState | null>(
    null,
  );
  const [backendConfig, setBackendConfig] = useState<BackendConfig | null>(
    null,
  );
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    setLocalSettings(settings);
  }, [settings]);

  useEffect(() => {
    const load = async () => {
      setLoading(true);
      setError("");
      try {
        const [configState, health] = await Promise.all([
          api.fetchBackendConfig(),
          api.fetchHealth().catch(() => null),
        ]);
        setBackendState(configState);
        setBackendConfig(configState.config);
        if (health) {
          setServerInfo(health);
        }
      } catch (e) {
        setError(e instanceof Error ? e.message : "Failed to load settings");
      } finally {
        setLoading(false);
      }
    };

    load();
  }, [setServerInfo]);

  const hasDashboardChanges = useMemo(
    () => !deepEqual(localSettings, settings),
    [localSettings, settings],
  );

  const hasBackendConfigChanges = useMemo(
    () =>
      Boolean(
        backendConfig &&
        backendState &&
        !deepEqual(backendConfig, backendState.config),
      ),
    [backendConfig, backendState],
  );

  const hasBackendChanges = hasBackendConfigChanges;
  const hasChanges = hasDashboardChanges || hasBackendChanges;
  const restartRequired =
    backendState?.restartRequired || serverInfo?.restartRequired || false;
  const restartReasons =
    backendState?.restartReasons || serverInfo?.restartReasons || [];
  const sensitiveEndpointsEnabled = backendConfig
    ? [
        backendConfig.security.allowEvaluate,
        backendConfig.security.allowMacro,
        backendConfig.security.allowScreencast,
        backendConfig.security.allowDownload,
        backendConfig.security.allowCookies,
        backendConfig.security.allowUpload,
        backendConfig.security.allowFileScheme,
      ].some(Boolean)
    : false;
  const idpiEnabled = backendConfig
    ? backendConfig.security.idpi.enabled
    : false;
  const idpiAllowedDomains = backendConfig
    ? backendConfig.security.allowedDomains
    : [];
  const idpiWildcard = idpiAllowedDomains.includes("*");
  const idpiDomainsConfigured = idpiAllowedDomains.length > 0 && !idpiWildcard;
  const attachAllowedHosts = backendConfig
    ? backendConfig.security.attach.allowHosts
    : [];
  const attachWildcard = attachAllowedHosts.includes("*");

  const updateBackendSection: UpdateBackendSection = (section, patch) => {
    setBackendConfig((current) =>
      current
        ? {
            ...current,
            [section]: { ...current[section], ...patch },
          }
        : current,
    );
  };

  const handleReset = () => {
    if (backendState) {
      setBackendConfig(backendState.config);
    }
    setLocalSettings(settings);
    setError("");
    setNotice("");
  };

  const handleSave = async () => {
    if (!hasChanges || !backendConfig) {
      return;
    }

    setSaving(true);
    setError("");
    setNotice("");

    try {
      let latestBackendState = backendState;

      if (hasDashboardChanges) {
        setSettings(localSettings);
      }

      if (hasBackendConfigChanges) {
        const saved = await api.saveBackendConfig(backendConfig);
        latestBackendState = saved;
        setBackendState(saved);
        setBackendConfig(saved.config);
      }

      if (hasBackendChanges) {
        setNotice(backendSaveNotice(latestBackendState));
      }

      const health = await api.fetchHealth().catch(() => null);
      if (health) {
        setServerInfo(health);
      }

      if (!hasBackendChanges) {
        setNotice("Dashboard preferences saved in this browser.");
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to save settings");
    } finally {
      setSaving(false);
    }
  };

  return {
    serverInfo,
    localSettings,
    setLocalSettings,
    backendState,
    backendConfig,
    loading,
    saving,
    error,
    notice,
    hasChanges,
    restartRequired,
    restartReasons,
    sensitiveEndpointsEnabled,
    idpiEnabled,
    idpiWildcard,
    idpiDomainsConfigured,
    attachWildcard,
    updateBackendSection,
    handleReset,
    handleSave,
  };
}
