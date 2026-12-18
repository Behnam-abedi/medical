export type ProxyProtocol = "http" | "socks5";

export interface ProxyConfig {
  enabled: boolean;
  protocol: ProxyProtocol;
  host: string;
  port: number;
  username: string;
  password: string;
  updatedAt: string;
}

export interface ProxyTestResult {
  success: boolean;
  statusCode: number;
  latencyMs: number;
  targetUrl: string;
  routeMode: string;
  message: string;
}

export interface CredentialsTransferResult {
  filePath: string;
  count: number;
  skippedCount: number;
  message: string;
}

interface SettingsExtBinding {
  GetProxySettings: () => Promise<ProxyConfig>;
  SaveProxySettings: (cfg: ProxyConfig) => Promise<ProxyConfig>;
  TestProxyConnection: (targetUrl: string) => Promise<ProxyTestResult>;
  GetCredentialValue: (key: string) => Promise<string>;
  SelectCredentialsExportPath: () => Promise<string>;
  SelectCredentialsImportPath: () => Promise<string>;
  ExportCredentialsFile: (outputPath: string) => Promise<CredentialsTransferResult>;
  ImportCredentialsFile: (sourcePath: string) => Promise<CredentialsTransferResult>;
}

function getBinding(): SettingsExtBinding {
  const win = window as unknown as {
    go?: { app?: { App?: SettingsExtBinding } };
  };
  const binding = win.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export const getProxySettings = () => getBinding().GetProxySettings();
export const saveProxySettings = (cfg: ProxyConfig) => getBinding().SaveProxySettings(cfg);
export const testProxyConnection = (targetUrl = "") =>
  getBinding().TestProxyConnection(targetUrl);

export const getCredentialValue = (key: string) => getBinding().GetCredentialValue(key);
export const selectCredentialsExportPath = () => getBinding().SelectCredentialsExportPath();
export const selectCredentialsImportPath = () => getBinding().SelectCredentialsImportPath();
export const exportCredentialsFile = (outputPath: string) =>
  getBinding().ExportCredentialsFile(outputPath);
export const importCredentialsFile = (sourcePath: string) =>
  getBinding().ImportCredentialsFile(sourcePath);