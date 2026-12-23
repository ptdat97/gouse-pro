/**
 * Đọc tệp CSV biến thể.
 *
 * Tệp thật do Excel xuất ra: có BOM, dấu phân cách là phẩy hoặc chấm phẩy tùy
 * cài đặt vùng, và ô có dấu phẩy thì nằm trong ngoặc kép. Đọc bằng `split(",")`
 * làm lệch cột mà không báo gì — mã SKU rơi vào cột size.
 */

export interface VariantRow {
  color?: string;
  size?: string;
  color_hex?: string;
  sku_code: string;
  barcode?: string;
  weight_gram?: number;
  length_mm?: number;
  width_mm?: number;
  height_mm?: number;
}

export interface ParsedVariants {
  rows: VariantRow[];
  /** Số dòng trong TỆP của từng phần tử `rows`, để chỉ đúng chỗ trong Excel. */
  lines: number[];
  /** Lỗi làm tệp không gửi đi được. */
  errors: string[];
}

type Column = keyof VariantRow;

const NUMERIC: ReadonlySet<Column> = new Set([
  "weight_gram",
  "length_mm",
  "width_mm",
  "height_mm",
]);

/** Nhãn cột trong tệp mẫu, cũng là thứ hiện trong thông báo lỗi. */
export const COLUMN_LABELS: Record<Column, string> = {
  color: "Màu",
  size: "Size",
  sku_code: "Mã SKU",
  color_hex: "Mã màu",
  barcode: "Mã vạch",
  weight_gram: "Khối lượng (g)",
  length_mm: "Dài (mm)",
  width_mm: "Rộng (mm)",
  height_mm: "Cao (mm)",
};

const COLUMNS = Object.keys(COLUMN_LABELS) as Column[];

/** Bỏ dấu, hoa thường và ký tự lạ: "Mã SKU", "ma_sku" và "MA SKU" là một. */
function headerKey(s: string): string {
  return s
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/đ/gi, "d")
    .toLowerCase()
    .replace(/[^a-z0-9]/g, "");
}

const HEADERS = new Map<string, Column>([
  ...COLUMNS.map((c) => [headerKey(COLUMN_LABELS[c]), c] as const),
  ...COLUMNS.map((c) => [headerKey(c), c] as const),
  ["sku", "sku_code"],
  ["khoiluong", "weight_gram"],
  ["dai", "length_mm"],
  ["rong", "width_mm"],
  ["cao", "height_mm"],
]);

/** Tách CSV thành ô, kèm số dòng bắt đầu của mỗi bản ghi. */
function readRecords(text: string, delimiter: string): { line: number; cells: string[] }[] {
  const records: { line: number; cells: string[] }[] = [];
  let cells: string[] = [];
  let cell = "";
  let quoted = false;
  let line = 1;
  let start = 1;

  const endRecord = () => {
    cells.push(cell);
    records.push({ line: start, cells });
    cells = [];
    cell = "";
  };

  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === "\n") line++;
    if (quoted) {
      if (ch !== '"') cell += ch;
      else if (text[i + 1] === '"') {
        cell += '"';
        i++;
      } else quoted = false;
    } else if (ch === '"' && cell === "") quoted = true;
    else if (ch === delimiter) {
      cells.push(cell);
      cell = "";
    } else if (ch === "\n") {
      endRecord();
      start = line;
    } else cell += ch;
  }
  if (cell !== "" || cells.length > 0) endRecord();
  return records;
}

function guessDelimiter(firstLine: string): string {
  const count = (d: string) => firstLine.split(d).length;
  return [",", ";", "\t"].reduce((best, d) => (count(d) > count(best) ? d : best));
}

export function parseVariantCsv(raw: string): ParsedVariants {
  const text = raw.replace(/^\ufeff/, "").replace(/\r\n?/g, "\n");
  const delimiter = guessDelimiter(text.split("\n", 1)[0] ?? "");
  const records = readRecords(text, delimiter).filter((r) =>
    r.cells.some((c) => c.trim() !== ""),
  );
  const out: ParsedVariants = { rows: [], lines: [], errors: [] };

  const header = records.shift();
  if (!header) return { ...out, errors: ["Tệp rỗng."] };

  const columns = header.cells.map((h) => HEADERS.get(headerKey(h)));
  // Cột lạ là lỗi, không bỏ qua: gõ nhầm "Mã SKU" mà im lặng thì mất cả cột.
  header.cells.forEach((h, i) => {
    if (h.trim() !== "" && !columns[i]) out.errors.push(`Không hiểu cột "${h.trim()}".`);
  });
  const repeated = columns.find((c, i) => c && columns.indexOf(c) !== i);
  if (repeated) out.errors.push(`Cột "${COLUMN_LABELS[repeated]}" xuất hiện hai lần.`);
  if (!columns.includes("sku_code")) {
    out.errors.push(`Thiếu cột "${COLUMN_LABELS.sku_code}".`);
  }
  if (out.errors.length > 0) return out;

  for (const record of records) {
    const row: VariantRow = { sku_code: "" };
    record.cells.forEach((value, i) => {
      const column = columns[i];
      const text = value.trim();
      if (text === "") return;
      if (!column) {
        out.errors.push(`Dòng ${record.line}: thừa ô "${text}".`);
      } else if (NUMERIC.has(column)) {
        // Chỉ nhận số nguyên viết liền: "1.200" là 1200 hay 1,2 tùy người gõ.
        if (/^\d{1,9}$/.test(text)) Object.assign(row, { [column]: Number(text) });
        else {
          out.errors.push(
            `Dòng ${record.line}: ${COLUMN_LABELS[column]} phải là số nguyên viết liền, đang là "${text}".`,
          );
        }
      } else Object.assign(row, { [column]: text });
    });
    out.rows.push(row);
    out.lines.push(record.line);
  }
  if (out.rows.length === 0) out.errors.push("Tệp chỉ có dòng tiêu đề.");
  return out;
}

/** Đổi `rows[3].sku_code` của máy chủ thành "Dòng 5, Mã SKU". */
export function describeRowField(field: string, lines: number[]): string {
  const match = /^rows\[(\d+)\]\.(\w+)$/.exec(field);
  if (!match) return field;
  const label = COLUMN_LABELS[match[2] as Column] ?? match[2];
  return `Dòng ${lines[Number(match[1])] ?? "?"}, ${label}`;
}

/** Tệp mẫu. BOM để Excel đọc đúng tiếng Việt. */
export function variantCsvTemplate(slug: string): string {
  const code = (slug || "sp").toUpperCase();
  const rows = [
    COLUMNS.map((c) => COLUMN_LABELS[c]),
    ["Đen", "M", `${code}-DEN-M`, "#000000", "", "250", "300", "200", "30"],
    ["Đen", "L", `${code}-DEN-L`, "#000000", "", "260", "300", "200", "30"],
  ];
  return "\ufeff" + rows.map((r) => r.join(",")).join("\r\n") + "\r\n";
}
