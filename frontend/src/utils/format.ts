export type NumeralStyle = "fa" | "en";
export type CalendarMode = "jalali" | "gregorian";

const CALENDAR_STORAGE_KEY = "medmarket_calendar";
const PERSIAN_DIGITS = ["۰", "۱", "۲", "۳", "۴", "۵", "۶", "۷", "۸", "۹"];

let activeCalendarMode: CalendarMode = (() => {
  try {
    return typeof localStorage !== "undefined" &&
      localStorage.getItem(CALENDAR_STORAGE_KEY) === "gregorian"
      ? "gregorian"
      : "jalali";
  } catch {
    return "jalali";
  }
})();

export function getActiveCalendarMode(): CalendarMode {
  return activeCalendarMode;
}

export function setActiveCalendarMode(mode: CalendarMode): void {
  activeCalendarMode = mode;
}

export function toDigits(value: string, style: NumeralStyle): string {
  if (style === "en") {
    return value;
  }
  return value.replace(/\d/g, (digit) => PERSIAN_DIGITS[Number(digit)] ?? digit);
}

export function formatNumber(
  value: number | null | undefined,
  style: NumeralStyle
): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "—";
  }
  const formatted = new Intl.NumberFormat("en-US", {
    maximumFractionDigits: 2,
  }).format(value);
  return toDigits(formatted, style);
}

export function formatToman(
  value: number | null | undefined,
  style: NumeralStyle
): string {
  if (value === null || value === undefined) {
    return "نامشخص";
  }
  return `${formatNumber(value, style)} تومان`;
}

function getDatePartsForCalendar(
  date: Date,
  calendar: CalendarMode,
  withTime: boolean
): Record<string, string> {
  const locale =
    calendar === "gregorian"
      ? "en-US-u-ca-gregory-nu-latn"
      : "en-US-u-ca-persian-nu-latn";
  const parts = new Intl.DateTimeFormat(locale, {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    ...(withTime
      ? {
          hour: "2-digit",
          minute: "2-digit",
          second: "2-digit",
          hourCycle: "h23" as const,
        }
      : {}),
  }).formatToParts(date);

  const out: Record<string, string> = {};
  for (const part of parts) {
    if (part.type !== "literal") {
      out[part.type] = part.value;
    }
  }
  return out;
}

export function formatDateTime(
  isoString: string | null | undefined,
  style: NumeralStyle,
  calendar: CalendarMode = activeCalendarMode
): string {
  if (!isoString) {
    return "—";
  }
  const date = new Date(isoString);
  if (Number.isNaN(date.getTime())) {
    return toDigits(isoString, style);
  }
  const p = getDatePartsForCalendar(date, calendar, true);
  const raw = `${p.year ?? "0000"}/${p.month ?? "00"}/${p.day ?? "00"}، ${p.hour ?? "00"}:${p.minute ?? "00"}:${p.second ?? "00"}`;
  return toDigits(raw, style);
}

export function formatDateOnly(
  isoString: string | null | undefined,
  style: NumeralStyle,
  calendar: CalendarMode = activeCalendarMode
): string {
  if (!isoString) {
    return "—";
  }
  const date = new Date(isoString);
  if (Number.isNaN(date.getTime())) {
    return toDigits(isoString, style);
  }
  const p = getDatePartsForCalendar(date, calendar, false);
  return toDigits(`${p.year ?? "0000"}/${p.month ?? "00"}/${p.day ?? "00"}`, style);
}

export function formatYearMonth(
  ym: string | null | undefined,
  style: NumeralStyle,
  calendar: CalendarMode = activeCalendarMode
): string {
  const trimmed = (ym ?? "").trim();
  if (!trimmed) {
    return "—";
  }
  const normalized = trimmed.replace(/\//g, "-");
  const match = normalized.match(/^(\d{4})-(\d{1,2})$/);
  if (!match) {
    return toDigits(trimmed, style);
  }
  const year = Number(match[1]);
  const month = Number(match[2]);
  if (!Number.isFinite(year) || !Number.isFinite(month) || month < 1 || month > 12) {
    return toDigits(trimmed, style);
  }

  if (calendar === "gregorian") {
    return toDigits(`${String(year).padStart(4, "0")}/${String(month).padStart(2, "0")}`, style);
  }

  // روز ۱۵ام ماه میلادی نگاشت یک‌به‌یک با ماه شمسی متناظر ایجاد می‌کند.
  const midMonthUTC = new Date(Date.UTC(year, month - 1, 15, 12, 0, 0));
  const p = getDatePartsForCalendar(midMonthUTC, "jalali", false);
  return toDigits(`${p.year ?? year}/${(p.month ?? String(month)).padStart(2, "0")}`, style);
}
