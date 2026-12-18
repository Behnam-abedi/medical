import type { ErrorActionResult } from "./bridge";

interface ErrorClearBinding {
  DeleteErrorItems: (errorIds: number[]) => Promise<ErrorActionResult>;
  ClearAllErrors: () => Promise<ErrorActionResult>;
}

function getBinding(): ErrorClearBinding {
  const win = window as unknown as {
    go?: { app?: { App?: ErrorClearBinding } };
  };
  const binding = win.go?.app?.App;
  if (!binding) {
    throw new Error(
      "ارتباط با هسته Wails برقرار نیست. لطفاً برنامه را از طریق wails dev یا فایل اجرایی اجرا کنید."
    );
  }
  return binding;
}

export const deleteErrorItems = (errorIds: number[]) =>
  getBinding().DeleteErrorItems(errorIds);

export const clearAllErrors = () => getBinding().ClearAllErrors();