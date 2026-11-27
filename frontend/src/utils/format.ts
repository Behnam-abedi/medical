export type NumeralStyle = "fa" | "en";

const PERSIAN_DIGITS = ["۰", "۱", "۲", "۳", "۴", "۵", "۶", "۷", "۸", "۹"];

export function toDigits(value: string | number, style: NumeralStyle): string {
  const str = String(value);
  if (style === "en") {
    return str;
  }
  return str.replace(/\d/g, (digit) => PERSIAN_DIGITS[Number(digit)] ?? digit);
}

export function formatNumber(
  value: number | null | undefined,
  style: NumeralStyle
): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "—";
  }
  const formatted = new Intl.NumberFormat(style === "fa" ? "fa-IR" : "en-US").format(value);
  return toDigits(formatted, style);
}

export function formatToman(
  value: number | null | undefined,
  style: NumeralStyle
): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "ثبت نشده";
  }
  return `${formatNumber(value, style)} تومان`;
}

export function formatDateTime(
  isoString: string | null | undefined,
  style: NumeralStyle
): string {
  if (!isoString) {
    return "—";
  }
  const date = new Date(isoString);
  if (Number.isNaN(date.getTime())) {
    return isoString;
  }
  const formatted = new Intl.DateTimeFormat("fa-IR", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  }).format(date);

  return style === "en"
    ? formatted.replace(/[۰-۹]/g, (ch) => String(PERSIAN_DIGITS.indexOf(ch)))
    : formatted;
}