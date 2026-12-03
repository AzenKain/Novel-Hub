import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  buildDomTtsTextMap,
  clearHighlight,
  extractRangeText,
  extractTextFromHtml,
  getCharacterOffsetOfRange,
  getTextNodeIndex,
  getVisibleTtsStartPoint,
  highlightTextRangeFromNode,
  highlightTtsTextMapRange,
  resolveToTextNode,
  saveSelection,
  scrollToTextOffset,
} from "./readerHighlight";

function render(html: string): HTMLElement {
  const container = document.createElement("div");
  container.innerHTML = html;
  document.body.appendChild(container);
  return container;
}

function textNodes(container: HTMLElement): Node[] {
  const walker = document.createTreeWalker(
    container,
    NodeFilter.SHOW_TEXT,
    null,
  );
  const out: Node[] = [];
  while (walker.nextNode()) out.push(walker.currentNode);
  return out;
}

beforeEach(() => {
  document.body.innerHTML = "";
});

describe("getCharacterOffsetOfRange", () => {
  it("maps single- and multi-node selections", () => {
    const container = render("hello <b>world</b>!");
    const range = document.createRange();
    range.setStart(container.firstChild!, 1);
    range.setEnd(container.querySelector("b")!.firstChild!, 3);
    expect(getCharacterOffsetOfRange(container, range)).toEqual({
      start: 1,
      end: 9,
    });

    const single = document.createRange();
    single.setStart(container.firstChild!, 1);
    single.setEnd(container.firstChild!, 4);
    expect(getCharacterOffsetOfRange(container, single)).toEqual({
      start: 1,
      end: 4,
    });
  });

  it("maps element boundary containers to document offsets", () => {
    const container = render("<p>first</p><p>second</p>");
    const root = container;
    const range = document.createRange();
    range.setStart(root, 0);
    range.setEnd(root, root.childNodes.length);
    expect(getCharacterOffsetOfRange(container, range)).toEqual({
      start: 0,
      end: 11,
    });
  });
  it("handles whitespace, equal, and unresolved ranges", () => {
    const container = render("   ");
    const whitespace = document.createRange();
    whitespace.selectNodeContents(container);
    expect(getCharacterOffsetOfRange(container, whitespace)).toEqual({
      start: 0,
      end: 3,
    });
    const equal = document.createRange();
    equal.setStart(container.firstChild!, 1);
    equal.setEnd(container.firstChild!, 1);
    expect(getCharacterOffsetOfRange(container, equal)).toBeNull();
    const outside = document.createTextNode("outside");
    const unresolved = document.createRange();
    unresolved.setStart(outside, 0);
    unresolved.setEnd(outside, 2);
    expect(getCharacterOffsetOfRange(container, unresolved)).toBeNull();
  });
});
describe("getTextNodeIndex", () => {
  it("numbers text nodes in document order across nesting", () => {
    const container = render("<p>one</p><div><span>two</span>three</div>");
    const nodes = textNodes(container);

    expect(nodes.map((n) => n.textContent)).toEqual(["one", "two", "three"]);
    nodes.forEach((node, i) => {
      expect(getTextNodeIndex(container, node)).toBe(i);
    });
  });

  it("returns -1 for a node outside the container", () => {
    const container = render("<p>inside</p>");
    const stranger = render("<p>outside</p>");

    expect(getTextNodeIndex(container, textNodes(stranger)[0])).toBe(-1);
  });
});

describe("resolveToTextNode", () => {
  it("passes a text node through, clamping an offset past its length", () => {
    const container = render("<p>hello</p>");
    const node = textNodes(container)[0];

    expect(resolveToTextNode(container, node, 2)).toEqual({
      textNode: node,
      textOffset: 2,
    });
    expect(resolveToTextNode(container, node, 99)).toEqual({
      textNode: node,
      textOffset: 5,
    });
  });

  it("maps an element + child index onto the text node underneath", () => {
    const container = render("<div><p>first</p><p>second</p></div>");
    const outer = container.firstElementChild as HTMLElement;

    const resolved = resolveToTextNode(container, outer, 1);
    expect(resolved?.textNode.textContent).toBe("second");
    expect(resolved?.textOffset).toBe(0);
  });

  it("rejects nodes belonging to a different container", () => {
    const container = render("<p>inside</p>");
    const stranger = render("<p>outside</p>");

    expect(resolveToTextNode(container, textNodes(stranger)[0], 0)).toBeNull();
    expect(
      resolveToTextNode(
        container,
        stranger.firstElementChild as HTMLElement,
        0,
      ),
    ).toBeNull();
  });
});

describe("saveSelection", () => {
  it("records the trimmed text plus a node index the DOM can be re-walked with", () => {
    const container = render("<p>alpha</p><p>  beta  </p>");
    const target = textNodes(container)[1];

    const range = document.createRange();
    range.setStart(target, 0);
    range.setEnd(target, target.textContent!.length);

    expect(saveSelection(container, range)).toEqual({
      selectedText: "beta",
      textNodeIndex: 1,
      offset: 0,
      startIndex: 5,
      endIndex: 13,
    });
  });

  it("captures document-relative char offsets so highlighting survives a later DOM rebuild", () => {
    const container = render("<p>alpha</p><p>  beta  </p>");
    const target = textNodes(container)[1];

    const range = document.createRange();
    range.setStart(target, 0);
    range.setEnd(target, target.textContent!.length);

    const saved = saveSelection(container, range);
    expect(saved?.startIndex).toBe(5);
    expect(saved?.endIndex).toBe(13);
    expect(saved?.endIndex).toBeGreaterThan(saved!.startIndex);
  });

  it("returns null when the range starts outside the container", () => {
    const container = render("<p>inside</p>");
    const stranger = render("<p>outside</p>");

    const range = document.createRange();
    const node = textNodes(stranger)[0];
    range.setStart(node, 0);
    range.setEnd(node, 3);

    expect(saveSelection(container, range)).toBeNull();
  });

  it("preserves paragraph breaks when selecting across multiple paragraphs", () => {
    const container = render(
      "<p>First paragraph text.</p><p>Second paragraph text.</p><p>Third paragraph text.</p>",
    );
    const range = document.createRange();
    range.setStart(container.firstChild!, 0);
    range.setEnd(container.lastChild!, container.lastChild!.childNodes.length);

    const saved = saveSelection(container, range);
    expect(saved).not.toBeNull();
    expect(saved?.selectedText).toBe(
      "First paragraph text.\n\nSecond paragraph text.\n\nThird paragraph text.",
    );
  });
});

describe("extractRangeText", () => {
  it("preserves newlines between paragraph tags", () => {
    const container = render("<p>Paragraph one.</p><p>Paragraph two.</p>");
    const range = document.createRange();
    range.setStart(container.firstChild!, 0);
    range.setEnd(container.lastChild!, container.lastChild!.childNodes.length);

    expect(extractRangeText(range)).toBe("Paragraph one.\n\nParagraph two.");
  });

  it("handles br tags as line breaks", () => {
    const container = render("<div>Line one<br>Line two</div>");
    const range = document.createRange();
    range.selectNodeContents(container);

    expect(extractRangeText(range)).toBe("Line one\nLine two");
  });

  it("returns single-line string for inline elements without spurious newlines", () => {
    const container = render("<p>Hello <strong>bold</strong> world</p>");
    const range = document.createRange();
    range.selectNodeContents(container);

    expect(extractRangeText(range)).toBe("Hello bold world");
  });
});

describe("extractTextFromHtml", () => {
  it("drops script and style content and collapses whitespace", () => {
    const text = extractTextFromHtml(
      "<div>Hello\n\n  world<script>evil()</script><style>.a{color:red}</style></div>",
    );

    expect(text).toBe("Hello world");
  });

  it("returns an empty string for empty input", () => {
    expect(extractTextFromHtml("")).toBe("");
  });

  it("falls back to the raw html when the rendered container yields nothing", () => {
    const empty = render("");

    expect(extractTextFromHtml("<p>from html</p>", empty)).toBe("from html");
  });
});

describe("scrollToTextOffset", () => {
  let scrolled: Element[];
  beforeEach(() => {
    scrolled = [];
    Element.prototype.scrollIntoView = function () {
      scrolled.push(this);
    };
  });

  it("resolves an offset that lands inside a later text node", () => {
    const container = render("<p>0123456789</p><p>abcdefghij</p>");

    expect(scrollToTextOffset(container, 12)).toBe(true);
    expect(scrolled).toHaveLength(1);
    expect(scrolled[0].textContent).toBe("abcdefghij");
  });

  it("refuses offsets before the start, and past the end", () => {
    const container = render("<p>short</p>");

    expect(scrollToTextOffset(container, 0)).toBe(true);
    expect(scrollToTextOffset(container, -5)).toBe(false);
    expect(scrollToTextOffset(container, 500)).toBe(false);
  });
});

describe("getVisibleTtsStartPoint", () => {
  it("extracts from offset 0 when whole text node is visible at the beginning", () => {
    const container = render("<p>First line of chapter</p><p>Second line</p>");
    container.classList.add("reader-mode-single");
    const result = getVisibleTtsStartPoint(container);
    expect(result.text).toContain("First line of chapter");
    expect(result.startPoint?.offset).toBe(0);
  });

  it("extracts from overflowed text offset on current page when paragraph starts on previous page", () => {
    const container = render(
      "<p>Paragraph one line one. Paragraph one line two on page two.</p><p>Paragraph two.</p>",
    );
    container.classList.add("reader-mode-single");
    Object.defineProperty(container, "clientWidth", {
      value: 800,
      configurable: true,
    });

    const originalGetBCR = container.getBoundingClientRect;
    container.getBoundingClientRect = () => ({
      left: 100,
      right: 900,
      top: 50,
      bottom: 700,
      width: 800,
      height: 650,
      x: 100,
      y: 50,
      toJSON: () => {},
    });

    const originalGetClientRects = Range.prototype.getClientRects;
    Range.prototype.getClientRects = function () {
      const nodeText = this.startContainer.textContent || "";
      if (nodeText.includes("Paragraph one line one")) {
        if (this.startOffset >= 24) {
          return [
            {
              left: 100,
              right: 800,
              top: 60,
              bottom: 90,
              width: 700,
              height: 30,
              x: 100,
              y: 60,
              toJSON: () => {},
            } as DOMRect,
          ] as unknown as DOMRectList;
        }
        return [
          {
            left: -700,
            right: 0,
            top: 60,
            bottom: 90,
            width: 700,
            height: 30,
            x: -700,
            y: 60,
            toJSON: () => {},
          } as DOMRect,
          {
            left: 100,
            right: 800,
            top: 60,
            bottom: 90,
            width: 700,
            height: 30,
            x: 100,
            y: 60,
            toJSON: () => {},
          } as DOMRect,
        ] as unknown as DOMRectList;
      }
      return originalGetClientRects.call(this);
    };

    try {
      const result = getVisibleTtsStartPoint(container);
      expect(result.startPoint).not.toBeNull();
      expect(result.startPoint?.textNodeIndex).toBe(0);
      expect(result.startPoint?.offset).toBe(24);
      expect(result.text).toBe(
        "Paragraph one line two on page two.Paragraph two.",
      );
      expect(result.text.startsWith("Paragraph one line two")).toBe(true);
    } finally {
      Range.prototype.getClientRects = originalGetClientRects;
      container.getBoundingClientRect = originalGetBCR;
    }
  });
});

describe("buildDomTtsTextMap and highlightTtsTextMapRange", () => {
  function withCssHighlights(fn: (store: Map<string, { ranges: Range[] }>) => void) {
    const store = new Map<string, { ranges: Range[] }>();
    const origCss = (globalThis as Record<string, unknown>).CSS;
    const origHl = (window as unknown as Record<string, unknown>).Highlight;
    class MockHighlight {
      ranges: Range[];
      priority = 0;
      constructor(...ranges: Range[]) {
        this.ranges = ranges;
      }
    }
    (globalThis as Record<string, unknown>).CSS = { highlights: store };
    (window as unknown as Record<string, unknown>).Highlight = MockHighlight;
    try {
      fn(store);
    } finally {
      (globalThis as Record<string, unknown>).CSS = origCss;
      (window as unknown as Record<string, unknown>).Highlight = origHl;
    }
  }

  it("extracts PDF textLayer while skipping toolbars/endOfContent and highlights mapped word", () => {
    withCssHighlights((store) => {
      const root = render(`
        <div class="pdf-toolbar"><button>Fit width</button><span>240%</span></div>
        <div class="overflow-auto">
          <div data-pdf-page="1">
            <div class="textLayer">
              <span>DO</span><span>DUY</span><span>KHANH</span>
              <div class="endOfContent"></div>
            </div>
          </div>
          <div data-pdf-page="2">
            <div class="textLayer"><span>SUMMARY</span></div>
          </div>
        </div>
      `);

      const map = buildDomTtsTextMap(root, { mode: "visible" });
      expect(map.text).toBe("DO DUY KHANH\nSUMMARY");

      const wordIdx = map.text.indexOf("KHANH");
      highlightTtsTextMapRange(map, wordIdx, 5, root);
      const hl = store.get("tts-active-word");
      expect(hl).toBeDefined();
      expect(hl!.ranges[0].toString()).toBe("KHANH");
    });
  });

  it("extracts main PPTX deck slides excluding filmstrip and highlights active word", () => {
    withCssHighlights((store) => {
      const root = render(`
        <div>
          <aside><div class="deck-slide-surface"><p>Filmstrip Copy</p></div></aside>
          <div class="deck-slide-frame">
            <div class="deck-slide-surface">
              <p>Hello</p><p>Presentation</p>
            </div>
          </div>
        </div>
      `);

      const map = buildDomTtsTextMap(root, { mode: "visible" });
      expect(map.text).toBe("Hello Presentation");

      const wordIdx = map.text.indexOf("Presentation");
      highlightTtsTextMapRange(map, wordIdx, 12, root);
      expect(store.get("tts-active-word")?.ranges[0].toString()).toBe(
        "Presentation",
      );
    });
  });

  it("extracts XLSX gridcells excluding column/row headers and highlights active cell", () => {
    withCssHighlights((store) => {
      const root = render(`
        <div class="grid-toolbar"><button>Formulas</button></div>
        <div role="grid">
          <div role="columnheader">A</div>
          <div role="rowheader">1</div>
          <div role="gridcell">Revenue</div>
          <div role="gridcell">120</div>
        </div>
      `);

      const map = buildDomTtsTextMap(root, { mode: "visible" });
      expect(map.text).toBe("Revenue\n120");

      const wordIdx = map.text.indexOf("120");
      highlightTtsTextMapRange(map, wordIdx, 3, root);
      expect(store.get("tts-active-word")?.ranges[0].toString()).toBe("120");
    });
  });

  it("slices accurately for selection and fromRange modes", () => {
    const root = render(`
      <div data-pdf-page="1">
        <div class="textLayer">
          <span>Alpha Beta</span><span>Gamma Delta</span>
        </div>
      </div>
    `);
    const spans = root.querySelectorAll(".textLayer span");
    const selRange = document.createRange();
    selRange.setStart(spans[0].firstChild!, 6); // "Beta"
    selRange.setEnd(spans[1].firstChild!, 5); // "Gamma"

    const selMap = buildDomTtsTextMap(root, {
      mode: "selection",
      range: selRange,
    });
    expect(selMap.text).toBe("Beta Gamma");

    const fromMap = buildDomTtsTextMap(root, {
      mode: "fromRange",
      range: selRange,
    });
    expect(fromMap.text).toBe("Beta Gamma Delta");
  });

  it("extracts Word surfaces excluding headers/footers, supports viewport culling, and highlights words", () => {
    withCssHighlights((store) => {
      const root = render(`
        <div data-tts-scroll-viewport="true">
          <div data-word-page="1">
            <header>Header Note</header>
            <div data-word-tts-surface="true"><p>Trang bia dau tien</p></div>
            <footer>1</footer>
          </div>
          <div data-word-page="2">
            <header>Header Note</header>
            <div data-word-tts-surface="true"><p>Chuong mot gioi thieu</p></div>
            <footer>2</footer>
          </div>
          <div data-word-page="3">
            <div data-word-tts-surface="true"><p>Noi dung tiep theo</p></div>
          </div>
        </div>
      `);

      const viewport = root.querySelector<HTMLElement>(
        '[data-tts-scroll-viewport="true"]',
      )!;
      const surfaces = root.querySelectorAll<HTMLElement>(
        '[data-word-tts-surface="true"]',
      );

      // Simulate scrolled viewport where page 1 is above viewport and page 2 is visible
      vi.spyOn(viewport, "getBoundingClientRect").mockReturnValue({
        top: 500,
        bottom: 1200,
        left: 0,
        right: 800,
        width: 800,
        height: 700,
        x: 0,
        y: 500,
        toJSON: () => ({}),
      });
      vi.spyOn(surfaces[0], "getBoundingClientRect").mockReturnValue({
        top: 0,
        bottom: 400,
        left: 0,
        right: 794,
        width: 794,
        height: 400,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      });
      vi.spyOn(surfaces[1], "getBoundingClientRect").mockReturnValue({
        top: 510,
        bottom: 900,
        left: 0,
        right: 794,
        width: 794,
        height: 390,
        x: 0,
        y: 510,
        toJSON: () => ({}),
      });
      vi.spyOn(surfaces[2], "getBoundingClientRect").mockReturnValue({
        top: 920,
        bottom: 1320,
        left: 0,
        right: 794,
        width: 794,
        height: 400,
        x: 0,
        y: 920,
        toJSON: () => ({}),
      });

      const visibleMap = buildDomTtsTextMap(root, { mode: "visible" });
      expect(visibleMap.text).toBe(
        "Chuong mot gioi thieu\nNoi dung tiep theo",
      );
      expect(visibleMap.text).not.toContain("Header Note");
      expect(visibleMap.text).not.toContain("Trang bia dau tien");

      const wordIdx = visibleMap.text.indexOf("gioi");
      highlightTtsTextMapRange(visibleMap, wordIdx, 4, root);
      expect(store.get("tts-active-word")?.ranges[0].toString()).toBe("gioi");

      const selRange = document.createRange();
      const ch1Text = surfaces[1].querySelector("p")!.firstChild!;
      selRange.setStart(ch1Text, 11); // "gioi thieu"
      selRange.setEnd(ch1Text, 21);
      const fromMap = buildDomTtsTextMap(root, {
        mode: "fromRange",
        range: selRange,
      });
      expect(fromMap.text).toBe("gioi thieu\nNoi dung tiep theo");
    });
  });

  it("uses outer word-page host rect for culling when inner content-visibility surface reports zero rect", () => {
    const root = render(`
      <div data-tts-scroll-viewport="true">
        <div data-word-page="1">
          <div data-word-tts-surface="true"><p>Trang so 1</p></div>
        </div>
        <div data-word-page="2">
          <div data-word-tts-surface="true"><p>Trang so 2</p></div>
        </div>
        <div data-word-page="3">
          <div data-word-tts-surface="true"><p>Trang so 3</p></div>
        </div>
      </div>
    `);

    const viewport = root.querySelector<HTMLElement>(
      '[data-tts-scroll-viewport="true"]',
    )!;
    const pages = root.querySelectorAll<HTMLElement>("[data-word-page]");
    const surfaces = root.querySelectorAll<HTMLElement>(
      '[data-word-tts-surface="true"]',
    );

    vi.spyOn(viewport, "getBoundingClientRect").mockReturnValue({
      top: 0,
      bottom: 700,
      left: 0,
      right: 800,
      width: 800,
      height: 700,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });

    // Inner surfaces skipped by content-visibility report 0x0, while outer [data-word-page] hosts retain geometry
    surfaces.forEach((s) => {
      vi.spyOn(s, "getBoundingClientRect").mockReturnValue({
        top: 0,
        bottom: 0,
        left: 0,
        right: 0,
        width: 0,
        height: 0,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      });
    });
    vi.spyOn(pages[0], "getBoundingClientRect").mockReturnValue({
      top: -1800,
      bottom: -900,
      left: 0,
      right: 794,
      width: 794,
      height: 900,
      x: 0,
      y: -1800,
      toJSON: () => ({}),
    });
    vi.spyOn(pages[1], "getBoundingClientRect").mockReturnValue({
      top: -850,
      bottom: -20,
      left: 0,
      right: 794,
      width: 794,
      height: 830,
      x: 0,
      y: -850,
      toJSON: () => ({}),
    });
    vi.spyOn(pages[2], "getBoundingClientRect").mockReturnValue({
      top: 40,
      bottom: 840,
      left: 0,
      right: 794,
      width: 794,
      height: 800,
      x: 0,
      y: 40,
      toJSON: () => ({}),
    });

    const visibleMap = buildDomTtsTextMap(root, { mode: "visible" });
    expect(visibleMap.text).toBe("Trang so 3");
  });

  it("uses instant scroll on far off-screen jumps and throttles consecutive smooth scrolls in highlightTtsTextMapRange", () => {
    withCssHighlights(() => {
      clearHighlight();
      const origRaf = window.requestAnimationFrame;
      window.requestAnimationFrame = ((cb: FrameRequestCallback) => {
        cb(0);
        return 0;
      }) as typeof window.requestAnimationFrame;

      const root = render(`
        <div data-tts-scroll-viewport="true">
          <div data-word-page="1">
            <div data-word-tts-surface="true"><p>Chuong mot noi dung</p></div>
          </div>
        </div>
      `);
      const viewport = root.querySelector<HTMLElement>(
        '[data-tts-scroll-viewport="true"]',
      )!;
      Object.defineProperty(viewport, "scrollHeight", {
        configurable: true,
        value: 8000,
      });
      Object.defineProperty(viewport, "clientHeight", {
        configurable: true,
        value: 600,
      });
      Object.defineProperty(viewport, "scrollTop", {
        configurable: true,
        value: 4000,
      });
      const scrollToSpy = vi.fn();
      viewport.scrollTo = scrollToSpy;

      vi.spyOn(viewport, "getBoundingClientRect").mockReturnValue({
        top: 0,
        bottom: 600,
        left: 0,
        right: 800,
        width: 800,
        height: 600,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      });

      const map = buildDomTtsTextMap(root, { mode: "visible" });
      let nowMs = 1000;
      const nowSpy = vi.spyOn(Date, "now").mockImplementation(() => nowMs);
      let rectTop = -2500; // Far jump > 1.25 * 600 above viewport
      const origGetBoundingClientRect = Range.prototype.getBoundingClientRect;
      Range.prototype.getBoundingClientRect = () =>
        ({
          top: rectTop,
          bottom: rectTop + 20,
          left: 10,
          right: 60,
          width: 50,
          height: 20,
          x: 10,
          y: rectTop,
          toJSON: () => ({}),
        }) as DOMRect;

      try {
        highlightTtsTextMapRange(map, 0, 6, root);
        expect(scrollToSpy).toHaveBeenCalledTimes(1);
        expect(scrollToSpy).toHaveBeenLastCalledWith(
          expect.objectContaining({ behavior: "auto" }),
        );

        // Nearby off-screen boundary within 350ms cooldown is skipped so scroll isn't interrupted
        rectTop = 700;
        nowMs = 1120;
        highlightTtsTextMapRange(map, 7, 3, root);
        expect(scrollToSpy).toHaveBeenCalledTimes(1);

        // After 350ms cooldown, nearby scroll uses smooth behavior
        nowMs = 1500;
        highlightTtsTextMapRange(map, 11, 3, root);
        expect(scrollToSpy).toHaveBeenCalledTimes(2);
        expect(scrollToSpy).toHaveBeenLastCalledWith(
          expect.objectContaining({ behavior: "smooth" }),
        );
      } finally {
        clearHighlight();
        Range.prototype.getBoundingClientRect = origGetBoundingClientRect;
        nowSpy.mockRestore();
        window.requestAnimationFrame = origRaf;
      }
    });
  });

  it("uses instant scroll on far jumps and throttles nearby smooth scrolls in highlightTextRangeFromNode", () => {
    withCssHighlights(() => {
      clearHighlight();
      const origRaf = window.requestAnimationFrame;
      window.requestAnimationFrame = ((cb: FrameRequestCallback) => {
        cb(0);
        return 0;
      }) as typeof window.requestAnimationFrame;

      const wrapper = render(`
        <div class="overflow-y-auto">
          <div class="reader-prose"><p>Doan van dai trong EPUB va TXT</p></div>
        </div>
      `);
      const scrollable = wrapper.querySelector<HTMLElement>(".overflow-y-auto")!;
      const container = wrapper.querySelector<HTMLElement>(".reader-prose")!;

      Object.defineProperty(scrollable, "scrollHeight", {
        configurable: true,
        value: 6000,
      });
      Object.defineProperty(scrollable, "clientHeight", {
        configurable: true,
        value: 500,
      });
      Object.defineProperty(scrollable, "scrollTop", {
        configurable: true,
        value: 3000,
      });
      const scrollToSpy = vi.fn();
      scrollable.scrollTo = scrollToSpy;

      vi.spyOn(scrollable, "getBoundingClientRect").mockReturnValue({
        top: 0,
        bottom: 500,
        left: 0,
        right: 700,
        width: 700,
        height: 500,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      });

      let nowMs = 2000;
      const nowSpy = vi.spyOn(Date, "now").mockImplementation(() => nowMs);
      let rectTop = -1500; // Far jump > 1.25 * 500
      const origGetClientRects = Range.prototype.getClientRects;
      Range.prototype.getClientRects = () => {
        const item = {
          top: rectTop,
          bottom: rectTop + 20,
          left: 10,
          right: 60,
          width: 50,
          height: 20,
          x: 10,
          y: rectTop,
          toJSON: () => ({}),
        } as DOMRect;
        return [item] as unknown as DOMRectList;
      };

      try {
        highlightTextRangeFromNode(container, null, 0, 4);
        expect(scrollToSpy).toHaveBeenCalledTimes(1);
        expect(scrollToSpy).toHaveBeenLastCalledWith(
          expect.objectContaining({ behavior: "auto" }),
        );

        rectTop = 580; // nearby outside bottom
        nowMs = 2100;
        highlightTextRangeFromNode(container, null, 5, 3);
        expect(scrollToSpy).toHaveBeenCalledTimes(1);

        nowMs = 2450;
        highlightTextRangeFromNode(container, null, 9, 3);
        expect(scrollToSpy).toHaveBeenCalledTimes(2);
        expect(scrollToSpy).toHaveBeenLastCalledWith(
          expect.objectContaining({ behavior: "smooth" }),
        );
      } finally {
        clearHighlight();
        Range.prototype.getClientRects = origGetClientRects;
        nowSpy.mockRestore();
        window.requestAnimationFrame = origRaf;
      }
    });
  });
});
