import { resolveCfiRange } from "./epubCfi";
import { sanitizeReaderHtml } from "@/utils/readerHtml";

const ensureHighlightStyle = () => {
  if (typeof document === "undefined") return;
  const styleId = "tts-active-word-style";
  if (!document.getElementById(styleId)) {
    const style = document.createElement("style");
    style.id = styleId;
    style.textContent = `
      ::highlight(tts-active-word) {
        background-color: rgba(59, 130, 246, 0.45) !important;
        color: inherit !important;
        text-decoration: underline !important;
        text-decoration-color: #2563eb !important;
        text-underline-offset: 4px !important;
        border-radius: 4px !important;
      }
      ::highlight(search-result-match) {
        background-color: rgba(250, 204, 21, 0.75) !important;
        color: #000000 !important;
        outline: 2px solid #ca8a04 !important;
        border-radius: 4px !important;
      }
      ::highlight(reader-active-selection) {
        background-color: rgba(59, 130, 246, 0.35) !important;
        color: inherit !important;
        border-radius: 3px !important;
      }
      ::highlight(user-highlight-yellow), ::highlight(user-highlight-default) {
        background-color: rgba(254, 240, 138, 0.65) !important;
        color: inherit !important;
        border-bottom: 2px dashed #eab308 !important;
      }
      ::highlight(user-highlight-green) {
        background-color: rgba(187, 247, 208, 0.65) !important;
        color: inherit !important;
        border-bottom: 2px dashed #22c55e !important;
      }
      ::highlight(user-highlight-blue) {
        background-color: rgba(191, 219, 254, 0.65) !important;
        color: inherit !important;
        border-bottom: 2px dashed #3b82f6 !important;
      }
      ::highlight(user-highlight-pink) {
        background-color: rgba(251, 207, 232, 0.65) !important;
        color: inherit !important;
        border-bottom: 2px dashed #ec4899 !important;
      }
      ::highlight(user-highlight-orange) {
        background-color: rgba(254, 215, 170, 0.65) !important;
        color: inherit !important;
        border-bottom: 2px dashed #f97316 !important;
      }
      ::highlight(user-highlight-purple) {
        background-color: rgba(233, 213, 255, 0.65) !important;
        color: inherit !important;
        border-bottom: 2px dashed #a855f7 !important;
      }
      ::highlight(user-highlight-red) {
        background-color: rgba(254, 202, 202, 0.65) !important;
        color: inherit !important;
        border-bottom: 2px dashed #ef4444 !important;
      }
      ::highlight(user-highlight-cyan) {
        background-color: rgba(153, 246, 228, 0.65) !important;
        color: inherit !important;
        border-bottom: 2px dashed #14b8a6 !important;
      }

            [data-theme="e-ink"] .reader-selection-toolbar {
        animation: none !important;
        transition: none !important;
        box-shadow: none !important;
        border: 2px solid #000000 !important;
      }
      [data-theme="e-ink"] ::highlight(reader-active-selection) {
        background-color: rgba(0, 0, 0, 0.15) !important;
        color: inherit !important;
      }
      [data-theme="e-ink"] ::highlight(user-highlight-yellow),
      [data-theme="e-ink"] ::highlight(user-highlight-default),
      [data-theme="e-ink"] ::highlight(user-highlight-green),
      [data-theme="e-ink"] ::highlight(user-highlight-blue),
      [data-theme="e-ink"] ::highlight(user-highlight-pink),
      [data-theme="e-ink"] ::highlight(user-highlight-orange),
      [data-theme="e-ink"] ::highlight(user-highlight-purple),
      [data-theme="e-ink"] ::highlight(user-highlight-red),
      [data-theme="e-ink"] ::highlight(user-highlight-cyan) {
        background-color: rgba(0, 0, 0, 0.12) !important;
        color: inherit !important;
        border-bottom: 2px dashed #000000 !important;
      }
    `;
    document.head.appendChild(style);
  }
};

export const setActiveSelectionHighlight = (
  range: Range | null,
  container?: HTMLElement | null,
  saved?: SavedSelection | null,
) => {
  if (
    typeof CSS !== "undefined" &&
    "highlights" in CSS &&
    typeof (window as any).Highlight !== "undefined"
  ) {
    ensureHighlightStyle();
    try {
      if (range) {
        let liveRange = range;
        if (
          liveRange.collapsed &&
          container &&
          saved &&
          typeof saved.startIndex === "number" &&
          typeof saved.endIndex === "number"
        ) {
          const fresh = createRangeFromCharOffset(
            container,
            saved.startIndex,
            saved.endIndex,
          );
          if (fresh) {
            liveRange = fresh;
          }
        }
        if (!liveRange.collapsed) {
          const activeSelHl = new (window as any).Highlight(liveRange);
          activeSelHl.priority = 1;
          (CSS as any).highlights.set("reader-active-selection", activeSelHl);
        } else {
          (CSS as any).highlights.delete("reader-active-selection");
        }
      } else {
        (CSS as any).highlights.delete("reader-active-selection");
      }
    } catch (e) {}
  }
};

export const clearActiveSelectionHighlight = () => {
  if (typeof CSS !== "undefined" && "highlights" in CSS) {
    try {
      (CSS as any).highlights.delete("reader-active-selection");
    } catch (e) {}
  }
};

let lastTtsPageTurnTime = 0;
let lastTtsTargetPageIndex = -1;
let lastTtsScrollTime = 0;
let lastTtsDomScrollTime = 0;

export const clearHighlight = () => {
  invalidateTextNodesCache();
  lastTtsPageTurnTime = 0;
  lastTtsTargetPageIndex = -1;
  lastTtsScrollTime = 0;
  lastTtsDomScrollTime = 0;
  if (typeof CSS !== "undefined" && "highlights" in CSS) {
    try {
      (CSS as any).highlights.delete("tts-active-word");
    } catch (e) {}
  }
};

export interface TtsStartPoint {
  textNodeIndex: number;
  offset: number;
}

export interface SavedSelection {
  selectedText: string;
  textNodeIndex: number;
  offset: number;
  startIndex: number;
  endIndex: number;
}

export const getCharacterOffsetOfRange = (
  container: HTMLElement,
  range: Range,
): { start: number; end: number } | null => {
  if (!container || !range) return null;
  const isWithin = (node: Node) =>
    node === container || container.contains(node);

  let fullRange: Range;
  try {
    fullRange = document.createRange();
    fullRange.selectNodeContents(container);
  } catch {
    return null;
  }
  const total = fullRange.toString().length;

  const boundaryOffset = (node: Node, offset: number): number | null => {
    try {
      const before = document.createRange();
      before.selectNodeContents(container);
      before.setEnd(node, offset);
      return before.toString().length;
    } catch {
      return null;
    }
  };

  const startIn = isWithin(range.startContainer);
  const endIn = isWithin(range.endContainer);

  if (!startIn && !endIn) {
    let spansContainer = false;
    try {
      spansContainer =
        range.compareBoundaryPoints(Range.START_TO_START, fullRange) < 0 &&
        range.compareBoundaryPoints(Range.END_TO_END, fullRange) > 0;
    } catch {
      spansContainer = false;
    }
    if (!spansContainer) return null;
    return { start: 0, end: total };
  }

  let startNode = range.startContainer;
  let startOffset = range.startOffset;
  let endNode = range.endContainer;
  let endOffset = range.endOffset;

  if (!startIn) {
    startNode = container;
    startOffset = 0;
  }
  if (!endIn) {
    endNode = container;
    endOffset = container.childNodes.length;
  }

  const start = boundaryOffset(startNode, startOffset);
  const end = boundaryOffset(endNode, endOffset);

  if (start === null || end === null) return null;
  if (end <= start) return null;
  if (total >= 0 && end > total) {
    if (start >= total) return null;
    return { start, end: total };
  }
  return { start, end };
};

export const getTextNodeIndex = (
  container: HTMLElement,
  targetNode: Node,
): number => {
  const treeWalker = document.createTreeWalker(
    container,
    NodeFilter.SHOW_TEXT,
    null,
  );
  let index = 0;
  while (treeWalker.nextNode()) {
    if (treeWalker.currentNode === targetNode) {
      return index;
    }
    index++;
  }
  return -1;
};

export const resolveToTextNode = (
  container: HTMLElement,
  node: Node,
  offset: number,
): { textNode: Node; textOffset: number } | null => {
  if (!node || !container) return null;

  if (node.nodeType === Node.TEXT_NODE) {
    const parent = node.parentNode;
    if (parent && container.contains(parent)) {
      return {
        textNode: node,
        textOffset: Math.min(offset, node.textContent?.length || 0),
      };
    }
    return null;
  }

  if (node.nodeType === Node.ELEMENT_NODE) {
    const elem = node as HTMLElement;
    if (!container.contains(elem) && elem !== container) return null;

    const childNodes = elem.childNodes;
    let targetChild: Node | null = null;
    if (offset < childNodes.length) {
      targetChild = childNodes[offset];
    } else if (childNodes.length > 0) {
      targetChild = childNodes[childNodes.length - 1];
    } else {
      targetChild = elem;
    }

    const treeWalker = document.createTreeWalker(
      container,
      NodeFilter.SHOW_TEXT,
      null,
    );

    while (treeWalker.nextNode()) {
      const textNode = treeWalker.currentNode;
      if (targetChild === textNode || targetChild.contains(textNode)) {
        return { textNode, textOffset: 0 };
      }
      if (
        targetChild.compareDocumentPosition(textNode) &
        Node.DOCUMENT_POSITION_FOLLOWING
      ) {
        return { textNode, textOffset: 0 };
      }
    }
  }

  return null;
};

/**
 * Extracts text from a DOM Range while preserving paragraph breaks and newlines.
 * Standard Range.toString() merges all text nodes without newlines between block elements.
 */
export const extractRangeText = (range: Range): string => {
  if (typeof window !== "undefined") {
    try {
      const sel = window.getSelection();
      if (sel && sel.rangeCount > 0) {
        const selText = sel.toString();
        if (selText && selText.includes("\n")) {
          return selText.trim();
        }
      }
    } catch {
      // Ignore errors in environments where getSelection is not available
    }
  }

  try {
    const fragment = range.cloneContents();
    const chunks: string[] = [];

    const isBlockTag = (tag: string) =>
      [
        "p",
        "div",
        "br",
        "li",
        "h1",
        "h2",
        "h3",
        "h4",
        "h5",
        "h6",
        "blockquote",
        "section",
        "article",
        "tr",
      ].includes(tag);

    const walk = (node: Node) => {
      if (node.nodeType === Node.TEXT_NODE) {
        const text = node.textContent || "";
        if (text) chunks.push(text);
        return;
      }

      if (node.nodeType === Node.DOCUMENT_FRAGMENT_NODE) {
        for (let i = 0; i < node.childNodes.length; i++) {
          walk(node.childNodes[i]);
        }
        return;
      }

      if (node.nodeType === Node.ELEMENT_NODE) {
        const el = node as HTMLElement;
        const tag = el.tagName.toLowerCase();

        if (tag === "br") {
          chunks.push("\n");
          return;
        }

        const isBlock = isBlockTag(tag);
        if (
          isBlock &&
          chunks.length > 0 &&
          !chunks[chunks.length - 1].endsWith("\n")
        ) {
          chunks.push("\n\n");
        }

        for (let i = 0; i < el.childNodes.length; i++) {
          walk(el.childNodes[i]);
        }

        if (
          isBlock &&
          chunks.length > 0 &&
          !chunks[chunks.length - 1].endsWith("\n")
        ) {
          chunks.push("\n\n");
        }
      }
    };

    walk(fragment);
    const combined = chunks
      .join("")
      .replace(/[ \t]+/g, " ")
      .replace(/\n[ \t]+/g, "\n")
      .replace(/[ \t]+\n/g, "\n")
      .replace(/\n{3,}/g, "\n\n")
      .trim();

    if (combined) {
      return combined;
    }
  } catch {
    // Fallback to range.toString()
  }

  return (range.toString() || "").trim();
};

export const saveSelection = (
  container: HTMLElement,
  range: Range,
): SavedSelection | null => {
  const selectedText = extractRangeText(range);
  if (!selectedText) return null;

  const offsets = getCharacterOffsetOfRange(container, range);
  if (!offsets || offsets.end <= offsets.start) return null;

  let textNodeIndex = -1;
  let textOffset = 0;

  const resolved = resolveToTextNode(
    container,
    range.startContainer,
    range.startOffset,
  );
  if (resolved) {
    textNodeIndex = getTextNodeIndex(container, resolved.textNode);
    textOffset = resolved.textOffset;
  }

  if (textNodeIndex < 0) {
    const fallbackRange = createRangeFromCharOffset(
      container,
      offsets.start,
      offsets.end,
    );
    if (fallbackRange) {
      const fallbackResolved = resolveToTextNode(
        container,
        fallbackRange.startContainer,
        fallbackRange.startOffset,
      );
      if (fallbackResolved) {
        textNodeIndex = getTextNodeIndex(container, fallbackResolved.textNode);
        textOffset = fallbackResolved.textOffset;
      }
    }
  }

  return {
    selectedText,
    textNodeIndex: Math.max(0, textNodeIndex),
    offset: textOffset,
    startIndex: offsets.start,
    endIndex: offsets.end,
  };
};

export const getTextFromHereFromSaved = (
  container: HTMLElement,
  saved: SavedSelection,
): string => {
  const treeWalker = document.createTreeWalker(
    container,
    NodeFilter.SHOW_TEXT,
    null,
  );

  let currentIndex = 0;
  let targetNode: Node | null = null;

  while (treeWalker.nextNode()) {
    if (currentIndex === saved.textNodeIndex) {
      targetNode = treeWalker.currentNode;
      break;
    }
    currentIndex++;
  }

  if (!targetNode) return saved.selectedText;

  try {
    const fromHereRange = document.createRange();
    fromHereRange.selectNodeContents(container);
    fromHereRange.setStart(targetNode, saved.offset);
    return fromHereRange.toString().trim();
  } catch (e) {
    return saved.selectedText;
  }
};

interface TextNodeCache {
  container: HTMLElement;
  nodes: Text[];
  lengths: number[];
}

let cachedTree: TextNodeCache | null = null;

export const getTextNodesCache = (container: HTMLElement): TextNodeCache => {
  if (
    cachedTree &&
    cachedTree.container === container &&
    container.isConnected &&
    cachedTree.nodes.length > 0 &&
    cachedTree.nodes[0].isConnected
  ) {
    return cachedTree;
  }
  const treeWalker = document.createTreeWalker(
    container,
    NodeFilter.SHOW_TEXT,
    null,
  );
  const nodes: Text[] = [];
  const lengths: number[] = [];
  while (treeWalker.nextNode()) {
    const node = treeWalker.currentNode as Text;
    nodes.push(node);
    lengths.push(node.textContent?.length || 0);
  }
  cachedTree = { container, nodes, lengths };
  return cachedTree;
};

export const invalidateTextNodesCache = () => {
  cachedTree = null;
};

export const highlightTextRangeFromNode = (
  container: HTMLElement,
  startPoint: TtsStartPoint | null,
  charIndex: number,
  length: number,
) => {
  ensureHighlightStyle();
  if (!container || length <= 0) return;

  const cache = getTextNodesCache(container);
  const { nodes, lengths } = cache;
  if (nodes.length === 0) return;

  const startIndex =
    startPoint &&
    startPoint.textNodeIndex >= 0 &&
    startPoint.textNodeIndex < nodes.length
      ? startPoint.textNodeIndex
      : 0;
  const startOffsetInFirstNode = startPoint
    ? Math.max(0, startPoint.offset)
    : 0;

  let startNode: Text | null = null;
  let startNodeOffset = 0;
  let endNode: Text | null = null;
  let endNodeOffset = 0;

  let currentGlobalOffset = 0;

  for (let i = startIndex; i < nodes.length; i++) {
    const node = nodes[i];
    const nodeLen = lengths[i];
    const offsetInNode = i === startIndex ? startOffsetInFirstNode : 0;
    const availableInNode = Math.max(0, nodeLen - offsetInNode);

    if (!startNode) {
      if (
        currentGlobalOffset + availableInNode > charIndex ||
        (currentGlobalOffset + availableInNode >= charIndex &&
          i === nodes.length - 1)
      ) {
        startNode = node;
        startNodeOffset =
          offsetInNode + Math.max(0, charIndex - currentGlobalOffset);
      }
    }

    if (startNode && !endNode) {
      const targetEndOffset = charIndex + length;
      if (
        currentGlobalOffset + availableInNode >= targetEndOffset ||
        i === nodes.length - 1
      ) {
        endNode = node;
        endNodeOffset = Math.min(
          nodeLen,
          offsetInNode + Math.max(0, targetEndOffset - currentGlobalOffset),
        );
        break;
      }
    }

    currentGlobalOffset += availableInNode;
  }

  if (!startNode) return;
  if (!endNode) {
    endNode = startNode;
    endNodeOffset = Math.min(
      startNode.textContent?.length || 0,
      startNodeOffset + length,
    );
  }

  try {
    const range = document.createRange();
    range.setStart(
      startNode,
      Math.min(startNodeOffset, startNode.textContent?.length || 0),
    );
    range.setEnd(
      endNode,
      Math.min(endNodeOffset, endNode.textContent?.length || 0),
    );

    if (
      typeof CSS !== "undefined" &&
      "highlights" in CSS &&
      typeof (window as any).Highlight !== "undefined"
    ) {
      const ttsHl = new (window as any).Highlight(range);
      ttsHl.priority = 3;
      (CSS as any).highlights.set("tts-active-word", ttsHl);
    }

    if (typeof requestAnimationFrame !== "undefined") {
      requestAnimationFrame(() => {
        try {
          const isPaged =
            container.classList?.contains("reader-mode-single") ||
            container.classList?.contains("reader-mode-double");
          const pagedContainer = (container.querySelector("body") ||
            container) as HTMLElement;

          if (
            isPaged &&
            pagedContainer.clientWidth > 0 &&
            typeof pagedContainer.scrollTo === "function"
          ) {
            const containerRect = pagedContainer.getBoundingClientRect();
            const rawRects = Array.from(range.getClientRects()).filter(
              (r) => r.width > 0 && r.height > 0,
            );
            const validRects =
              rawRects.length > 0
                ? rawRects
                : [range.getBoundingClientRect()].filter(
                    (r) => r.width > 0 && r.height > 0,
                  );
            if (validRects.length === 0) return;

            const isAlreadyVisible = validRects.some(
              (r) =>
                r.right > containerRect.left + 2 &&
                r.left < containerRect.right - 2,
            );
            if (isAlreadyVisible) {
              return;
            }

            const targetRect = validRects[validRects.length - 1];
            const pageGap = 40;
            const containerWidth =
              containerRect.width > 0
                ? containerRect.width
                : pagedContainer.clientWidth;
            const scrollStep = containerWidth + pageGap;
            const currentScrollLeft = pagedContainer.scrollLeft;
            const isRtl = container.classList?.contains("reader-dir-rtl");
            const relativeLeft =
              targetRect.left - containerRect.left + currentScrollLeft;
            const targetPageIndex = Math.max(
              0,
              Math.floor((relativeLeft + pageGap / 2) / scrollStep),
            );
            const currentCalculatedPage = Math.round(
              Math.abs(currentScrollLeft) / scrollStep,
            );

            if (
              targetPageIndex !== currentCalculatedPage &&
              targetPageIndex >= 0
            ) {
              const now = Date.now();
              if (
                targetPageIndex === lastTtsTargetPageIndex &&
                now - lastTtsPageTurnTime < 450
              ) {
                return;
              }
              lastTtsPageTurnTime = now;
              lastTtsTargetPageIndex = targetPageIndex;

              const targetLeft =
                Math.round(targetPageIndex * scrollStep) * (isRtl ? -1 : 1);
              pagedContainer.scrollTo({
                left: targetLeft,
                behavior: "smooth",
              });
            }
          } else {
            const rawRects = Array.from(range.getClientRects()).filter(
              (r) => r.width > 0 && r.height > 0,
            );
            const rect =
              rawRects.length > 0
                ? rawRects[rawRects.length - 1]
                : range.getBoundingClientRect();
            if (rect.width > 0 || rect.height > 0) {
              const scrollable =
                container.closest<HTMLElement>(".overflow-y-auto") ||
                container.parentElement;
              const containerRect = scrollable
                ? scrollable.getBoundingClientRect()
                : {
                    top: 0,
                    bottom: window.innerHeight,
                    height: window.innerHeight,
                  };
              const viewTop = containerRect.height > 0 ? containerRect.top : 0;
              const viewBottom =
                containerRect.height > 0
                  ? containerRect.bottom
                  : window.innerHeight;
              const viewHeight =
                scrollable?.clientHeight ||
                containerRect.height ||
                window.innerHeight ||
                800;

              if (rect.top < viewTop + 32 || rect.bottom > viewBottom - 32) {
                if (scrollable && typeof scrollable.scrollTo === "function") {
                  const delta = rect.top - viewTop - viewHeight * 0.4;
                  const isFarJump = Math.abs(delta) > viewHeight * 1.25;
                  const now = Date.now();
                  if (!isFarJump && now - lastTtsScrollTime < 350) {
                    return;
                  }
                  lastTtsScrollTime = now;
                  scrollable.scrollTo({
                    top: Math.max(0, scrollable.scrollTop + delta),
                    behavior: isFarJump ? "auto" : "smooth",
                  });
                }
              }
            }
          }
        } catch (e) {}
      });
    }
  } catch (e) {}
};

export const highlightTextRange = (
  container: HTMLElement,
  startChar: number,
  length: number,
) => {
  highlightTextRangeFromNode(container, null, startChar, length);
};

export const getVisibleTtsStartPoint = (
  container: HTMLElement,
  scrollContainer?: HTMLElement | null,
): { text: string; startPoint: TtsStartPoint | null } => {
  if (!container) return { text: "", startPoint: null };

  const isPaged =
    container.classList?.contains("reader-mode-single") ||
    container.classList?.contains("reader-mode-double");
  const pagedContainer = (container.querySelector("body") ||
    container) as HTMLElement;

  const treeWalker = document.createTreeWalker(
    container,
    NodeFilter.SHOW_TEXT,
    null,
  );

  let textNodeIndex = 0;
  let targetNode: Node | null = null;
  let targetNodeIndex = 0;
  let targetOffset = 0;
  let firstNonEmptyNode: Node | null = null;
  let firstNonEmptyNodeIndex = 0;

  if (
    isPaged &&
    (pagedContainer.clientWidth > 0 ||
      (typeof window !== "undefined" && window.innerWidth > 0))
  ) {
    const containerRect =
      pagedContainer.clientWidth > 0
        ? pagedContainer.getBoundingClientRect()
        : {
            left: 0,
            right: typeof window !== "undefined" ? window.innerWidth : 1024,
            top: 0,
            bottom: typeof window !== "undefined" ? window.innerHeight : 800,
            width: 1024,
            height: 800,
          };

    while (treeWalker.nextNode()) {
      const node = treeWalker.currentNode;
      const text = (node.textContent || "").trim();
      if (text.length > 0) {
        if (!firstNonEmptyNode) {
          firstNonEmptyNode = node;
          firstNonEmptyNodeIndex = textNodeIndex;
        }
        try {
          const range = document.createRange();
          range.selectNodeContents(node);
          const rawRects = Array.from(range.getClientRects());
          const rects =
            rawRects.length > 0 ? rawRects : [range.getBoundingClientRect()];

          let hasVisibleRect = false;
          let firstVisibleRectIndex = -1;

          for (let i = 0; i < rects.length; i++) {
            const r = rects[i];
            if (r.width === 0 && r.height === 0) continue;
            if (
              r.right > containerRect.left + 2 &&
              r.left < containerRect.right - 2 &&
              r.bottom > containerRect.top + 2 &&
              r.top < containerRect.bottom - 2
            ) {
              hasVisibleRect = true;
              if (firstVisibleRectIndex === -1) {
                firstVisibleRectIndex = i;
              }
            }
          }

          if (hasVisibleRect) {
            targetNode = node;
            targetNodeIndex = textNodeIndex;

            if (firstVisibleRectIndex === 0) {
              targetOffset = 0;
            } else {
              const nodeLen = node.textContent?.length || 0;
              let low = 0;
              let high = nodeLen;
              let foundOffset = 0;

              while (low <= high) {
                const mid = Math.floor((low + high) / 2);
                const subRange = document.createRange();
                subRange.setStart(node, mid);
                subRange.setEnd(node, nodeLen);
                const subRects = subRange.getClientRects();
                if (subRects.length === 0) {
                  high = mid - 1;
                  continue;
                }
                const firstSub = subRects[0];
                if (firstSub.right <= containerRect.left + 2) {
                  low = mid + 1;
                } else {
                  foundOffset = mid;
                  high = mid - 1;
                }
              }
              targetOffset = foundOffset;
            }
            break;
          }
        } catch (e) {}
      }
      textNodeIndex++;
    }
  } else {
    const scrollParent =
      scrollContainer ||
      container.closest(".overflow-y-auto") ||
      container.parentElement;
    const scrollRect = scrollParent
      ? scrollParent.getBoundingClientRect()
      : {
          top: 0,
          bottom: window.innerHeight,
          left: 0,
          right: window.innerWidth,
        };

    while (treeWalker.nextNode()) {
      const node = treeWalker.currentNode;
      const text = (node.textContent || "").trim();
      if (text.length > 0) {
        if (!firstNonEmptyNode) {
          firstNonEmptyNode = node;
          firstNonEmptyNodeIndex = textNodeIndex;
        }
        try {
          const range = document.createRange();
          range.selectNodeContents(node);
          const rawRects = Array.from(range.getClientRects());
          const rects =
            rawRects.length > 0 ? rawRects : [range.getBoundingClientRect()];

          let hasVisibleRect = false;
          let firstVisibleRectIndex = -1;

          for (let i = 0; i < rects.length; i++) {
            const r = rects[i];
            if (r.width === 0 && r.height === 0) continue;
            if (
              r.bottom >= scrollRect.top + 10 &&
              r.top < scrollRect.bottom - 10
            ) {
              hasVisibleRect = true;
              if (firstVisibleRectIndex === -1) {
                firstVisibleRectIndex = i;
              }
            }
          }

          if (hasVisibleRect) {
            targetNode = node;
            targetNodeIndex = textNodeIndex;

            if (firstVisibleRectIndex === 0) {
              targetOffset = 0;
            } else {
              const nodeLen = node.textContent?.length || 0;
              let low = 0;
              let high = nodeLen;
              let foundOffset = 0;

              while (low <= high) {
                const mid = Math.floor((low + high) / 2);
                const subRange = document.createRange();
                subRange.setStart(node, mid);
                subRange.setEnd(node, nodeLen);
                const subRects = subRange.getClientRects();
                if (subRects.length === 0) {
                  high = mid - 1;
                  continue;
                }
                const firstSub = subRects[0];
                if (firstSub.bottom < scrollRect.top + 10) {
                  low = mid + 1;
                } else {
                  foundOffset = mid;
                  high = mid - 1;
                }
              }
              targetOffset = foundOffset;
            }
            break;
          }
        } catch (e) {}
      }
      textNodeIndex++;
    }
  }

  if (!targetNode && firstNonEmptyNode) {
    targetNode = firstNonEmptyNode;
    targetNodeIndex = firstNonEmptyNodeIndex;
    targetOffset = 0;
  }

  if (targetNode) {
    try {
      const fromHereRange = document.createRange();
      fromHereRange.selectNodeContents(container);
      fromHereRange.setStart(targetNode, targetOffset);
      const rawText = fromHereRange.toString();
      if (rawText.trim()) {
        return {
          text: rawText,
          startPoint: {
            textNodeIndex: targetNodeIndex,
            offset: targetOffset,
          },
        };
      }
    } catch (e) {}
  }

  const fullText = extractTextFromHtml(container.innerHTML, container);
  return {
    text: fullText,
    startPoint: null,
  };
};

export const extractTextFromHtml = (
  html: string,
  renderedContainer?: HTMLElement | null,
) => {
  if (typeof document === "undefined" || !html) return "";

  if (renderedContainer) {
    const container = renderedContainer.cloneNode(true) as HTMLElement;
    container
      .querySelectorAll(
        "script, style, head, title, meta, noscript, svg, nav, .reader-settings-panel, button, [hidden], [style*='display: none'], [style*='display:none'], [style*='visibility: hidden'], [style*='visibility:hidden'], .d-none, .hidden, .invisible",
      )
      .forEach((el) => el.remove());
    const rawText = container.innerText || container.textContent || "";
    const cleaned = rawText.replace(/\s+/g, " ").trim();
    if (cleaned) return cleaned;
  }

  const cleanHtml = sanitizeReaderHtml(html);
  const temp = document.createElement("div");
  temp.innerHTML = cleanHtml;
  temp
    .querySelectorAll(
      "script, style, head, title, meta, noscript, svg, nav, [hidden], [style*='display: none'], [style*='display:none'], [style*='visibility: hidden'], [style*='visibility:hidden'], .d-none, .hidden, .invisible",
    )
    .forEach((el) => el.remove());
  const rawText = temp.textContent || temp.innerText || "";
  return rawText.replace(/\s+/g, " ").trim();
};

export const scrollToTextOffset = (
  container: HTMLElement,
  startChar: number,
): boolean => {
  if (!container || startChar < 0) return false;

  const treeWalker = document.createTreeWalker(
    container,
    NodeFilter.SHOW_TEXT,
    null,
  );
  let currentOffset = 0;
  let startNode: Node | null = null;
  let startNodeOffset = 0;

  while (treeWalker.nextNode()) {
    const node = treeWalker.currentNode;
    const nodeLength = node.textContent?.length || 0;
    if (
      currentOffset + nodeLength > startChar ||
      (startChar === 0 && nodeLength > 0)
    ) {
      startNode = node;
      startNodeOffset = Math.max(0, startChar - currentOffset);
      break;
    }
    currentOffset += nodeLength;
  }

  if (!startNode) return false;

  try {
    const range = document.createRange();
    range.setStart(startNode, startNodeOffset);
    range.setEnd(
      startNode,
      Math.min(startNodeOffset + 1, startNode.textContent?.length || 1),
    );

    const isPaged =
      container.classList?.contains("reader-mode-single") ||
      container.classList?.contains("reader-mode-double");
    const pagedContainer = (container.querySelector("body") ||
      container) as HTMLElement;

    if (
      isPaged &&
      pagedContainer.clientWidth > 0 &&
      typeof range.getBoundingClientRect === "function"
    ) {
      const rawRects = Array.from(range.getClientRects()).filter(
        (r) => r.width > 0 && r.height > 0,
      );
      const rangeRect =
        rawRects.length > 0
          ? rawRects[rawRects.length - 1]
          : range.getBoundingClientRect();
      const containerRect = pagedContainer.getBoundingClientRect();
      const pageGap = 40;
      const containerWidth =
        containerRect.width > 0
          ? containerRect.width
          : pagedContainer.clientWidth;
      const scrollStep = containerWidth + pageGap;
      const currentScrollLeft = pagedContainer.scrollLeft;
      const isRtl = container.classList?.contains("reader-dir-rtl");
      const relativeLeft =
        rangeRect.left - containerRect.left + currentScrollLeft;
      const pageIndex = Math.max(
        0,
        Math.floor((relativeLeft + pageGap / 2) / scrollStep),
      );
      pagedContainer.scrollTo({
        left: Math.round(pageIndex * scrollStep) * (isRtl ? -1 : 1),
        behavior: "smooth",
      });
      return true;
    }

    const el =
      range.startContainer.nodeType === Node.ELEMENT_NODE
        ? (range.startContainer as HTMLElement)
        : range.startContainer.parentElement;
    el?.scrollIntoView({ block: "center", behavior: "smooth" });
    return true;
  } catch (e) {
    return false;
  }
};

let searchHighlightTimer: ReturnType<typeof setTimeout> | null = null;
let activeClearListener: (() => void) | null = null;

export const clearSearchHighlight = () => {
  if (searchHighlightTimer) {
    clearTimeout(searchHighlightTimer);
    searchHighlightTimer = null;
  }
  if (activeClearListener) {
    document.removeEventListener("pointerdown", activeClearListener, true);
    document.removeEventListener("keydown", activeClearListener, true);
    activeClearListener = null;
  }
  try {
    if (typeof CSS !== "undefined" && "highlights" in CSS) {
      (CSS as any).highlights.delete("search-result-match");
    }
  } catch {}
};

export const scrollToSearchMatch = (
  container: HTMLElement,
  searchTerm: string,
  snippet?: string,
): boolean => {
  if (!container || (!searchTerm && !snippet)) return false;
  ensureHighlightStyle();

  const cleanTerm = (searchTerm || "").trim().toLowerCase();

  let markWord = "";
  let snippetPhrase = "";
  if (snippet) {
    const markMatch = snippet.match(/<mark[^>]*>(.*?)<\/mark>/i);
    if (markMatch) {
      markWord = markMatch[1]
        .replace(/<[^>]+>/g, "")
        .trim()
        .toLowerCase();
    }
    snippetPhrase = snippet
      .replace(/<[^>]+>/g, "")
      .replace(/&[a-z0-9#]+;/gi, " ")
      .replace(/\s*\.\.\.\s*/g, " ")
      .trim()
      .toLowerCase();
  }

  const treeWalker = document.createTreeWalker(
    container,
    NodeFilter.SHOW_TEXT,
    null,
  );

  const textNodes: Node[] = [];
  const nodeOffsets: { node: Node; start: number; len: number }[] = [];
  let accumulated = "";

  while (treeWalker.nextNode()) {
    const node = treeWalker.currentNode;
    const txt = node.textContent || "";
    textNodes.push(node);
    nodeOffsets.push({ node, start: accumulated.length, len: txt.length });
    accumulated += txt;
  }

  if (textNodes.length === 0) return false;

  const lowerAccum = accumulated.toLowerCase();
  let matchIndex = -1;
  let matchLength = cleanTerm.length || 1;

  if (snippetPhrase && snippetPhrase.length > 5) {
    matchIndex = lowerAccum.indexOf(snippetPhrase);
    if (matchIndex !== -1) {
      matchLength = snippetPhrase.length;
      if (markWord) {
        const markInSnippet = snippetPhrase.indexOf(markWord);
        if (markInSnippet !== -1) {
          matchIndex += markInSnippet;
          matchLength = markWord.length;
        }
      }
    } else {
      const words = snippetPhrase.split(/\s+/).filter((w) => w.length > 1);
      for (let w = Math.min(words.length, 5); w >= 2; w--) {
        for (let i = 0; i <= words.length - w; i++) {
          const sub = words.slice(i, i + w).join(" ");
          const subIdx = lowerAccum.indexOf(sub);
          if (subIdx !== -1) {
            matchIndex = subIdx;
            matchLength = sub.length;
            break;
          }
        }
        if (matchIndex !== -1) break;
      }
    }
  }

  if (matchIndex === -1 && markWord) {
    matchIndex = lowerAccum.indexOf(markWord);
    if (matchIndex !== -1) matchLength = markWord.length;
  }

  if (matchIndex === -1 && cleanTerm) {
    matchIndex = lowerAccum.indexOf(cleanTerm);
    if (matchIndex !== -1) matchLength = cleanTerm.length;
  }

  if (matchIndex === -1) return false;

  let targetNode: Node | null = null;
  let targetOffset = 0;
  for (const entry of nodeOffsets) {
    if (entry.start + entry.len > matchIndex) {
      targetNode = entry.node;
      targetOffset = Math.max(0, matchIndex - entry.start);
      break;
    }
  }

  if (!targetNode) return false;

  try {
    const range = document.createRange();
    range.setStart(targetNode, targetOffset);
    const nodeLen = targetNode.textContent?.length || 0;
    const endOff = Math.min(nodeLen, targetOffset + matchLength);
    range.setEnd(targetNode, endOff);

    if (
      typeof CSS !== "undefined" &&
      "highlights" in CSS &&
      typeof (window as any).Highlight !== "undefined"
    ) {
      clearSearchHighlight();

      const searchHl = new (window as any).Highlight(range);
      searchHl.priority = 10;
      (CSS as any).highlights.set("search-result-match", searchHl);

      searchHighlightTimer = setTimeout(() => {
        clearSearchHighlight();
      }, 2000);

      activeClearListener = () => {
        clearSearchHighlight();
      };

      setTimeout(() => {
        if (activeClearListener) {
          document.addEventListener("pointerdown", activeClearListener, true);
          document.addEventListener("keydown", activeClearListener, true);
        }
      }, 150);
    }

    const isPaged =
      container.classList?.contains("reader-mode-single") ||
      container.classList?.contains("reader-mode-double");
    const pagedContainer = (container.querySelector("body") ||
      container) as HTMLElement;

    if (
      isPaged &&
      pagedContainer.clientWidth > 0 &&
      typeof range.getBoundingClientRect === "function"
    ) {
      const rawRects = Array.from(range.getClientRects()).filter(
        (r) => r.width > 0 && r.height > 0,
      );
      const rangeRect =
        rawRects.length > 0
          ? rawRects[rawRects.length - 1]
          : range.getBoundingClientRect();
      const containerRect = pagedContainer.getBoundingClientRect();
      const pageGap = 40;
      const containerWidth =
        containerRect.width > 0
          ? containerRect.width
          : pagedContainer.clientWidth;
      const scrollStep = containerWidth + pageGap;
      const currentScrollLeft = pagedContainer.scrollLeft;
      const isRtl = container.classList?.contains("reader-dir-rtl");
      const relativeLeft =
        rangeRect.left - containerRect.left + currentScrollLeft;
      const pageIndex = Math.max(
        0,
        Math.floor((relativeLeft + pageGap / 2) / scrollStep),
      );
      pagedContainer.scrollTo({
        left: Math.round(pageIndex * scrollStep) * (isRtl ? -1 : 1),
        behavior: "smooth",
      });
      return true;
    }

    const el =
      range.startContainer.nodeType === Node.ELEMENT_NODE
        ? (range.startContainer as HTMLElement)
        : range.startContainer.parentElement;
    if (el) {
      el.scrollIntoView({ block: "center", behavior: "smooth" });
    }
    return true;
  } catch (e) {
    return false;
  }
};

export const getSelectionInfo = (container: HTMLElement, range: Range) => {
  const selectedText = range.toString().trim();

  const resolved = resolveToTextNode(
    container,
    range.startContainer,
    range.startOffset,
  );

  if (!resolved) {
    return {
      selectedText,
      textFromHere: selectedText,
      startPoint: null,
    };
  }

  const { textNode, textOffset } = resolved;
  const textNodeIndex = getTextNodeIndex(container, textNode);

  let textFromHere = selectedText;
  try {
    const fromHereRange = document.createRange();
    fromHereRange.selectNodeContents(container);
    fromHereRange.setStart(textNode, textOffset);
    textFromHere = fromHereRange.toString().trim();
  } catch (e) {}

  return {
    selectedText,
    textFromHere,
    startPoint: {
      textNodeIndex,
      offset: textOffset,
    } as TtsStartPoint,
  };
};

export const createRangeFromCharOffset = (
  container: HTMLElement,
  startChar: number,
  endChar: number,
): Range | null => {
  if (!container || startChar < 0 || endChar <= startChar) return null;
  const cache = getTextNodesCache(container);
  const { nodes, lengths } = cache;
  if (nodes.length === 0) return null;

  let currentOffset = 0;
  let startNode: Node | null = null;
  let startNodeOffset = 0;
  let endNode: Node | null = null;
  let endNodeOffset = 0;

  for (let i = 0; i < nodes.length; i++) {
    const node = nodes[i];
    const nodeLen = lengths[i];

    if (!startNode) {
      if (
        currentOffset + nodeLen > startChar ||
        (currentOffset + nodeLen >= startChar &&
          (i === nodes.length - 1 || startChar === 0))
      ) {
        startNode = node;
        startNodeOffset = Math.max(0, startChar - currentOffset);
      }
    }
    if (startNode && !endNode) {
      if (currentOffset + nodeLen >= endChar || i === nodes.length - 1) {
        endNode = node;
        endNodeOffset = Math.min(nodeLen, endChar - currentOffset);
        break;
      }
    }
    currentOffset += nodeLen;
  }

  if (startNode && !endNode) {
    endNode = startNode;
    endNodeOffset = Math.min(
      startNode.textContent?.length || 0,
      startNodeOffset + (endChar - startChar),
    );
  }

  if (startNode && endNode) {
    try {
      const range = document.createRange();
      range.setStart(
        startNode,
        Math.min(startNodeOffset, startNode.textContent?.length || 0),
      );
      range.setEnd(
        endNode,
        Math.min(endNodeOffset, endNode.textContent?.length || 0),
      );
      return range;
    } catch (e) {
      return null;
    }
  }
  return null;
};

export interface HighlightEntity {
  id: string;
  text_content: string;
  start_index: number;
  end_index: number;
  color: string;
  cfi_range?: string;
}

export const applyUserHighlights = (
  container: HTMLElement | null,
  highlights: HighlightEntity[],
) => {
  if (typeof document === "undefined" || !container) return;
  ensureHighlightStyle();

  const colorGroups: Record<string, Range[]> = {
    yellow: [],
    green: [],
    blue: [],
    pink: [],
    orange: [],
    purple: [],
    red: [],
    cyan: [],
    default: [],
  };

  if (!highlights || highlights.length === 0) {
    if (
      typeof CSS !== "undefined" &&
      "highlights" in CSS &&
      typeof (window as any).Highlight !== "undefined"
    ) {
      for (const color of Object.keys(colorGroups)) {
        try {
          (CSS as any).highlights.delete(`user-highlight-${color}`);
        } catch (e) {}
      }
    }
    return;
  }

  const cache = getTextNodesCache(container);
  const fullText = cache.nodes
    .map((n) => n.textContent || "")
    .join("")
    .normalize("NFC");

  for (const h of highlights) {
    if (!h.text_content || !h.text_content.trim()) continue;
    let range: Range | null = null;

    if (h.cfi_range) {
      range = resolveCfiRange(container, h.cfi_range);
    }

    if (
      !range &&
      typeof h.start_index === "number" &&
      typeof h.end_index === "number" &&
      h.end_index > h.start_index
    ) {
      range = createRangeFromCharOffset(container, h.start_index, h.end_index);
      if (range) {
        const normRange = range
          .toString()
          .normalize("NFC")
          .replace(/\s+/g, " ")
          .trim();
        const normTarget = (h.text_content || "")
          .normalize("NFC")
          .replace(/\s+/g, " ")
          .trim();
        if (
          normRange !== normTarget &&
          !normRange.includes(normTarget) &&
          !normTarget.includes(normRange)
        ) {
          range = null;
        }
      }
    }

    if (!range) {
      const targetText = (h.text_content || "").normalize("NFC").trim();
      let idx = fullText.indexOf(targetText);
      if (idx === -1) {
        try {
          const regexPattern = targetText
            .replace(/[.*+?^${}()|[\]\\]/g, "\\$&")
            .replace(/\s+/g, "\\s+");
          const match = new RegExp(regexPattern).exec(fullText);
          if (match) {
            idx = match.index;
            range = createRangeFromCharOffset(
              container,
              idx,
              idx + match[0].length,
            );
          }
        } catch (e) {}
      } else {
        range = createRangeFromCharOffset(
          container,
          idx,
          idx + targetText.length,
        );
      }
    }

    if (range) {
      const rawColor = (h.color || "").toLowerCase().trim();
      let colorKey = "yellow";
      if (
        rawColor === "#fef08a" ||
        rawColor === "#facc15" ||
        rawColor === "yellow"
      )
        colorKey = "yellow";
      else if (
        rawColor === "#bbf7d0" ||
        rawColor === "#4ade80" ||
        rawColor === "green"
      )
        colorKey = "green";
      else if (
        rawColor === "#bfdbfe" ||
        rawColor === "#60a5fa" ||
        rawColor === "blue"
      )
        colorKey = "blue";
      else if (
        rawColor === "#fbcfe8" ||
        rawColor === "#f472b6" ||
        rawColor === "pink"
      )
        colorKey = "pink";
      else if (
        rawColor === "#fed7aa" ||
        rawColor === "#fb923c" ||
        rawColor === "orange"
      )
        colorKey = "orange";
      else if (
        rawColor === "#e9d5ff" ||
        rawColor === "#c084fc" ||
        rawColor === "purple"
      )
        colorKey = "purple";
      else if (
        rawColor === "#fecaca" ||
        rawColor === "#f87171" ||
        rawColor === "red"
      )
        colorKey = "red";
      else if (
        rawColor === "#99f6e4" ||
        rawColor === "#2dd4bf" ||
        rawColor === "cyan"
      )
        colorKey = "cyan";
      else if (colorGroups[rawColor]) colorKey = rawColor;

      colorGroups[colorKey].push(range);
    }
  }

  if (
    typeof CSS !== "undefined" &&
    "highlights" in CSS &&
    typeof (window as any).Highlight !== "undefined"
  ) {
    for (const [color, ranges] of Object.entries(colorGroups)) {
      try {
        if (ranges.length > 0) {
          const userHl = new (window as any).Highlight(...ranges);
          userHl.priority = 2;
          (CSS as any).highlights.set(`user-highlight-${color}`, userHl);
        } else {
          (CSS as any).highlights.delete(`user-highlight-${color}`);
        }
      } catch (e) {}
    }
  }
};

export interface TtsTextSegment {
  node: Text;
  startOffset: number;
  endOffset: number;
  speechStart: number;
  speechEnd: number;
}

export interface TtsTextMap {
  text: string;
  segments: TtsTextSegment[];
}

export const buildDomTtsTextMap = (
  root: HTMLElement | null,
  options?: {
    range?: Range | null;
    mode?: "visible" | "selection" | "fromRange";
  },
): TtsTextMap => {
  if (!root || typeof document === "undefined") {
    return { text: "", segments: [] };
  }

  let containers = Array.from(
    root.querySelectorAll<HTMLElement>("[data-pdf-page] .textLayer"),
  );
  if (containers.length === 0) {
    containers = Array.from(
      root.querySelectorAll<HTMLElement>(
        ".deck-slide-frame .deck-slide-surface",
      ),
    );
  }
  if (containers.length === 0) {
    containers = Array.from(
      root.querySelectorAll<HTMLElement>('[role="grid"] [role="gridcell"]'),
    );
  }
  if (containers.length === 0) {
    containers = Array.from(
      root.querySelectorAll<HTMLElement>('[data-word-tts-surface="true"]'),
    );
  }
  if (containers.length === 0) {
    return { text: "", segments: [] };
  }

  const mode = options?.mode ?? "visible";
  const range = options?.range ?? null;
  const scrollViewport =
    root.querySelector<HTMLElement>('[data-tts-scroll-viewport="true"]') ||
    root.querySelector<HTMLElement>(".overflow-auto, .overflow-y-auto") ||
    root;
  const vp = scrollViewport.getBoundingClientRect();

  // Prune containers before walking text nodes so large Word/multi-page documents stay fast.
  let walkContainers = containers;
  if (mode === "selection" && range) {
    const intersecting = containers.filter((container) => {
      try {
        return range.intersectsNode(container);
      } catch {
        return true;
      }
    });
    if (intersecting.length > 0) {
      walkContainers = intersecting;
    }
  } else if (mode === "fromRange" && range) {
    let firstMatch = -1;
    for (let i = 0; i < containers.length; i++) {
      try {
        if (
          containers[i].contains(range.startContainer) ||
          range.intersectsNode(containers[i])
        ) {
          firstMatch = i;
          break;
        }
      } catch {
        firstMatch = i;
        break;
      }
    }
    if (firstMatch > 0) {
      walkContainers = containers.slice(firstMatch);
    }
  } else if (vp.width > 0 && vp.height > 0 && containers.length > 1) {
    let hasAnyRect = false;
    let firstOverlapIdx = -1;
    let firstBelowTopIdx = -1;
    for (let i = 0; i < containers.length; i++) {
      const host =
        containers[i].closest<HTMLElement>(
          "[data-word-page], [data-word-section], [data-pdf-page], .deck-slide-frame",
        ) || containers[i];
      let rect = containers[i].getBoundingClientRect();
      if (rect.height === 0 && rect.width === 0) {
        rect = host.getBoundingClientRect();
      }
      if (rect.height > 0 || rect.width > 0) {
        hasAnyRect = true;
        if (firstBelowTopIdx === -1 && rect.bottom >= vp.top + 4) {
          firstBelowTopIdx = i;
        }
        if (rect.bottom >= vp.top + 4 && rect.top <= vp.bottom - 4) {
          firstOverlapIdx = i;
          break;
        }
      }
    }
    const firstVisibleIdx =
      firstOverlapIdx !== -1
        ? firstOverlapIdx
        : Math.max(0, firstBelowTopIdx);
    if (hasAnyRect && firstVisibleIdx > 0) {
      walkContainers = containers.slice(firstVisibleIdx);
    }
  }

  const collected: { node: Text; container: HTMLElement }[] = [];
  for (const container of walkContainers) {
    const walker = document.createTreeWalker(
      container,
      NodeFilter.SHOW_TEXT,
      null,
    );
    while (walker.nextNode()) {
      const node = walker.currentNode as Text;
      const parent = node.parentElement;
      if (
        parent?.closest(
          'script, style, noscript, button, [aria-hidden="true"], .endOfContent',
        )
      ) {
        continue;
      }
      if ((node.textContent || "").trim().length === 0) {
        continue;
      }
      collected.push({ node, container });
    }
  }

  if (collected.length === 0) {
    return { text: "", segments: [] };
  }

  const slices: {
    node: Text;
    startOffset: number;
    endOffset: number;
    container: HTMLElement;
  }[] = [];

  if ((mode === "selection" || mode === "fromRange") && range) {
    if (mode === "selection") {
      for (const entry of collected) {
        let intersects = false;
        try {
          intersects = range.intersectsNode(entry.node);
        } catch {
          intersects = false;
        }
        if (!intersects) continue;
        const len = entry.node.textContent?.length || 0;
        const startOffset =
          entry.node === range.startContainer ? range.startOffset : 0;
        const endOffset =
          entry.node === range.endContainer ? range.endOffset : len;
        slices.push({
          node: entry.node,
          startOffset,
          endOffset,
          container: entry.container,
        });
      }
    } else {
      let startIdx = -1;
      for (let i = 0; i < collected.length; i++) {
        const entry = collected[i];
        if (entry.node === range.startContainer) {
          startIdx = i;
          break;
        }
        let intersects = false;
        try {
          intersects = range.intersectsNode(entry.node);
        } catch {
          intersects = false;
        }
        if (intersects) {
          startIdx = i;
          break;
        }
      }
      if (startIdx !== -1) {
        for (let i = startIdx; i < collected.length; i++) {
          const entry = collected[i];
          const len = entry.node.textContent?.length || 0;
          const startOffset =
            i === startIdx && entry.node === range.startContainer
              ? range.startOffset
              : 0;
          slices.push({
            node: entry.node,
            startOffset,
            endOffset: len,
            container: entry.container,
          });
        }
      }
    }
  } else {
    let startIdx = 0;
    let firstNodeStartOffset = 0;
    if (vp.width > 0 && vp.height > 0) {
      for (let i = 0; i < collected.length; i++) {
        try {
          const node = collected[i].node;
          const r = document.createRange();
          r.selectNodeContents(node);
          const rawRects = Array.from(r.getClientRects()).filter(
            (cr) => cr.width > 0 && cr.height > 0,
          );
          const rects =
            rawRects.length > 0 ? rawRects : [r.getBoundingClientRect()];

          let hasVisibleRect = false;
          let firstVisibleRectIdx = -1;
          for (let j = 0; j < rects.length; j++) {
            const cr = rects[j];
            if (cr.width === 0 && cr.height === 0) continue;
            if (cr.bottom >= vp.top + 4 && cr.top <= vp.bottom - 4) {
              hasVisibleRect = true;
              if (firstVisibleRectIdx === -1) {
                firstVisibleRectIdx = j;
              }
            }
          }

          if (hasVisibleRect) {
            startIdx = i;
            if (firstVisibleRectIdx > 0) {
              const nodeLen = node.textContent?.length || 0;
              let low = 0;
              let high = nodeLen;
              let foundOffset = 0;
              while (low <= high) {
                const mid = (low + high) >> 1;
                const subRange = document.createRange();
                subRange.setStart(node, mid);
                subRange.setEnd(node, nodeLen);
                const subRects = subRange.getClientRects();
                if (subRects.length === 0) {
                  high = mid - 1;
                  continue;
                }
                const firstSub = subRects[0];
                if (firstSub.bottom < vp.top + 4) {
                  low = mid + 1;
                } else {
                  foundOffset = mid;
                  high = mid - 1;
                }
              }
              firstNodeStartOffset = foundOffset;
            }
            break;
          }
        } catch {}
      }
    }
    for (let i = startIdx; i < collected.length; i++) {
      const entry = collected[i];
      slices.push({
        node: entry.node,
        startOffset: i === startIdx ? firstNodeStartOffset : 0,
        endOffset: entry.node.textContent?.length || 0,
        container: entry.container,
      });
    }
  }

  const parts: string[] = [];
  const segments: TtsTextSegment[] = [];
  let cursor = 0;
  let prevEndsWithSpace = true;
  let prevContainer: HTMLElement | null = null;

  for (const slice of slices) {
    const raw = slice.node.textContent || "";
    const lo = Math.max(0, Math.min(slice.startOffset, raw.length));
    const hi = Math.max(lo, Math.min(slice.endOffset, raw.length));
    let trimmedStart = lo;
    while (trimmedStart < hi && /\s/.test(raw[trimmedStart])) {
      trimmedStart++;
    }
    let trimmedEnd = hi;
    while (trimmedEnd > trimmedStart && /\s/.test(raw[trimmedEnd - 1])) {
      trimmedEnd--;
    }
    if (trimmedStart >= trimmedEnd) continue;

    const piece = raw.slice(trimmedStart, trimmedEnd);
    if (cursor > 0 && !prevEndsWithSpace && !/^\s/.test(piece)) {
      const sep = slice.container !== prevContainer ? "\n" : " ";
      parts.push(sep);
      cursor += sep.length;
    }

    segments.push({
      node: slice.node,
      startOffset: trimmedStart,
      endOffset: trimmedEnd,
      speechStart: cursor,
      speechEnd: cursor + piece.length,
    });
    parts.push(piece);
    cursor += piece.length;
    prevEndsWithSpace = /\s$/.test(piece);
    prevContainer = slice.container;
  }

  return { text: parts.join(""), segments };
};

export const highlightTtsTextMapRange = (
  map: TtsTextMap | null,
  charIndex: number,
  length: number,
  scrollContainer?: HTMLElement | null,
) => {
  ensureHighlightStyle();
  if (!map || map.segments.length === 0 || length <= 0) return;

  const segs = map.segments;
  let lo = 0;
  let hi = segs.length - 1;
  let startIdx = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (segs[mid].speechEnd > charIndex) {
      startIdx = mid;
      hi = mid - 1;
    } else {
      lo = mid + 1;
    }
  }

  const targetEnd = charIndex + length;
  if (startIdx === -1 || segs[startIdx].speechStart >= targetEnd) return;

  let endIdx = startIdx;
  while (endIdx + 1 < segs.length && segs[endIdx + 1].speechStart < targetEnd) {
    endIdx++;
  }

  const startSeg = segs[startIdx];
  const endSeg = segs[endIdx];
  if (!startSeg.node.isConnected || !endSeg.node.isConnected) return;

  const startMax = startSeg.node.textContent?.length || 0;
  const endMax = endSeg.node.textContent?.length || 0;
  const startNodeOffset = Math.min(
    startMax,
    Math.max(
      startSeg.startOffset,
      startSeg.startOffset + Math.max(0, charIndex - startSeg.speechStart),
    ),
  );
  const endNodeOffset = Math.min(
    endMax,
    endSeg.endOffset,
    Math.max(
      endSeg === startSeg ? startNodeOffset : endSeg.startOffset,
      endSeg.startOffset + Math.max(0, targetEnd - endSeg.speechStart),
    ),
  );

  try {
    const range = document.createRange();
    range.setStart(startSeg.node, startNodeOffset);
    range.setEnd(endSeg.node, endNodeOffset);

    if (
      typeof CSS !== "undefined" &&
      "highlights" in CSS &&
      typeof (window as any).Highlight !== "undefined"
    ) {
      const ttsHl = new (window as any).Highlight(range);
      ttsHl.priority = 3;
      (CSS as any).highlights.set("tts-active-word", ttsHl);
    }

    if (typeof requestAnimationFrame !== "undefined") {
      requestAnimationFrame(() => {
        try {
          const viewportEl =
            scrollContainer?.querySelector<HTMLElement>(
              '[data-tts-scroll-viewport="true"]',
            ) ||
            scrollContainer?.querySelector<HTMLElement>(
              ".overflow-auto, .overflow-y-auto",
            ) ||
            scrollContainer;
          const vp = viewportEl
            ? viewportEl.getBoundingClientRect()
            : {
                top: 0,
                bottom: window.innerHeight,
                height: window.innerHeight,
              };
          const viewHeight =
            (vp.height > 0 ? vp.height : viewportEl?.clientHeight) ||
            window.innerHeight ||
            800;
          const canScrollViewport = Boolean(
            viewportEl &&
            viewportEl.scrollHeight > viewportEl.clientHeight + 1 &&
            typeof viewportEl.scrollTo === "function",
          );
          const scrollToRect = (
            targetTop: number,
            fallbackEl: HTMLElement | null | undefined,
            forceAuto: boolean,
          ) => {
            const delta = targetTop - vp.top - viewHeight * 0.35;
            const isFarJump = forceAuto || Math.abs(delta) > viewHeight * 1.25;
            const now = Date.now();
            if (!isFarJump && now - lastTtsDomScrollTime < 350) {
              return false;
            }
            lastTtsDomScrollTime = now;
            const behavior: ScrollBehavior = isFarJump ? "auto" : "smooth";
            if (canScrollViewport && viewportEl) {
              viewportEl.scrollTo({
                top: Math.max(0, viewportEl.scrollTop + delta),
                behavior,
              });
            } else {
              fallbackEl?.scrollIntoView?.({
                behavior,
                block: isFarJump ? "start" : "center",
                inline: "nearest",
              });
            }
            return true;
          };

          const rect = range.getBoundingClientRect();
          if (rect.width === 0 && rect.height === 0) {
            const surfaceHost =
              startSeg.node.parentElement?.closest<HTMLElement>(
                "[data-word-page], [data-word-section], [data-word-tts-surface]",
              );
            const hostRect = surfaceHost?.getBoundingClientRect();
            if (
              surfaceHost &&
              hostRect &&
              (hostRect.width > 0 || hostRect.height > 0) &&
              (hostRect.top < vp.top + 32 || hostRect.bottom > vp.bottom - 32)
            ) {
              if (scrollToRect(hostRect.top, surfaceHost, true)) {
                requestAnimationFrame(() => {
                  try {
                    const revealed = range.getBoundingClientRect();
                    const curVp = viewportEl
                      ? viewportEl.getBoundingClientRect()
                      : { top: 0, bottom: window.innerHeight };
                    if (
                      (revealed.width > 0 || revealed.height > 0) &&
                      (revealed.top < curVp.top + 32 ||
                        revealed.bottom > curVp.bottom - 32)
                    ) {
                      scrollToRect(
                        revealed.top,
                        startSeg.node.parentElement,
                        true,
                      );
                    }
                  } catch {}
                });
              }
            }
            return;
          }
          if (rect.top < vp.top + 32 || rect.bottom > vp.bottom - 32) {
            scrollToRect(rect.top, startSeg.node.parentElement, false);
          }
        } catch {}
      });
    }
  } catch {}
};
