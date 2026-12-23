"use client";

import { useRouter, useSearchParams } from "next/navigation";
import * as React from "react";

import { MAX_SEARCH_LENGTH } from "@/lib/catalog-filter";

/**
 * Ô tìm kiếm ở đầu MỌI trang.
 *
 * `useSearchParams` cần ranh giới Suspense, nếu không `next build` hỏng. Phần chờ
 * là chính ô nhập, để đầu trang không nhảy bố cục.
 */
export function SearchBox() {
  return (
    <React.Suspense fallback={<SearchForm text="" />}>
      <SearchFromUrl />
    </React.Suspense>
  );
}

function SearchFromUrl() {
  const text = useSearchParams().get("q") ?? "";
  // `key`: bấm Back đổi từ khóa ở URL thì ô nhập phải đổi theo.
  return <SearchForm key={text} text={text} />;
}

function SearchForm({ text }: { text: string }) {
  const router = useRouter();

  // Từ khóa mới bắt đầu lại từ đầu, KHÔNG giữ bộ lọc cũ: đang lọc "Nam" mà tìm
  // "váy" sẽ ra rỗng, và khách kết luận cửa hàng không bán váy.
  function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const next = String(new FormData(e.currentTarget).get("q") ?? "").trim();
    router.push(next ? `/?${new URLSearchParams({ q: next })}` : "/");
  }

  return (
    <form className="search" role="search" action="/" onSubmit={onSubmit}>
      <input
        className="search__input"
        type="search"
        name="q"
        defaultValue={text}
        maxLength={MAX_SEARCH_LENGTH}
        placeholder="Tìm sản phẩm"
        aria-label="Tìm sản phẩm"
      />
      <button type="submit" className="search__submit">
        Tìm
      </button>
    </form>
  );
}
