"use client";

import * as React from "react";

export interface Choice {
  value: string;
  label: string;
  selected: boolean;
}

/** Một nhóm nút bật/tắt của bộ lọc. */
export function ChoiceFilter({
  title,
  rows,
  onToggle,
  onClear,
}: {
  title: string;
  /** Mỗi hàng một dãy nút; danh mục con nằm ở hàng dưới danh mục cha. */
  rows: Choice[][];
  onToggle: (value: string) => void;
  onClear?: () => void;
}) {
  const headingId = React.useId();
  return (
    <section className="loc" aria-labelledby={headingId}>
      <div className="loc__dau">
        <h2 id={headingId} className="loc__tieu-de">
          {title}
        </h2>
        {onClear && (
          <button type="button" className="loc__xoa" onClick={onClear}>
            Xóa
          </button>
        )}
      </div>
      {rows.map((row, i) => (
        <ul key={i} className="choices">
          {row.map((c) => (
            <li key={c.value}>
              <button
                type="button"
                className={`choice${c.selected ? " choice--selected" : ""}`}
                aria-pressed={c.selected}
                onClick={() => onToggle(c.value)}
              >
                {c.label}
              </button>
            </li>
          ))}
        </ul>
      ))}
    </section>
  );
}
