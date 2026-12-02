import { act } from "react";
import { createRoot } from "react-dom/client";
import { describe, expect, it, vi } from "vitest";
import { useReaderSelection } from "./useReaderSelection";

function setup(
  addHighlight: ReturnType<typeof vi.fn>,
  disabled = false,
) {
  const container = document.createElement("div");
  const content = document.createElement("div");
  content.textContent = "hello world";
  container.append(content);
  document.body.append(container);
  const ref = { current: content };
  let api: ReturnType<typeof useReaderSelection>;
  function Harness() {
    api = useReaderSelection({
      columnsRef: ref,
      contentRef: ref,
      savedSelectionRef: { current: null },
      ttsStartPointRef: { current: null },
      addHighlight,
      speak: vi.fn(),
      stop: vi.fn(),
      disabled,
    });
    return null;
  }
  const root = createRoot(container);
  act(() => root.render(<Harness />));
  return { root, container, content, getApi: () => api! };
}

describe("useReaderSelection highlight validation", () => {
  it("does not submit empty or equal selections", async () => {
    const add = vi.fn().mockResolvedValue(undefined);
    const { root, content, getApi } = setup(add);
    const range = document.createRange();
    range.setStart(content.firstChild!, 2);
    range.setEnd(content.firstChild!, 2);
    act(() => getApi().setSelectionRange(range));
    await act(async () => getApi().handleHighlight("yellow"));
    expect(add).not.toHaveBeenCalled();
    root.unmount();
  });

  it("submits exact selected text with document-relative offsets and optional note", async () => {
    const add = vi.fn().mockResolvedValue(undefined);
    const { root, content, getApi } = setup(add);
    const range = document.createRange();
    range.setStart(content.firstChild!, 1);
    range.setEnd(content.firstChild!, 6);
    act(() => getApi().setSelectionRange(range));
    await act(async () => getApi().handleHighlight("blue", "my note"));
    expect(add).toHaveBeenCalledWith(
      "ello ",
      1,
      6,
      "blue",
      undefined,
      "my note",
    );
    root.unmount();
  });

  it("ignores mouseup and selectionchange when disabled (e.g. PDF stage)", async () => {
    const add = vi.fn().mockResolvedValue(undefined);
    const { root, container, content, getApi } = setup(add, true);
    const range = document.createRange();
    range.setStart(content.firstChild!, 0);
    range.setEnd(content.firstChild!, 5);
    const sel = window.getSelection();
    sel?.removeAllRanges();
    sel?.addRange(range);

    await act(async () => {
      content.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
      document.dispatchEvent(new Event("selectionchange"));
      await new Promise((r) => setTimeout(r, 30));
    });

    expect(getApi().selectionRange).toBeNull();
    sel?.removeAllRanges();
    root.unmount();
    container.remove();
  });
});
