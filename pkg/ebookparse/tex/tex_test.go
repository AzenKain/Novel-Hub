package tex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTeXParser(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "paper.tex")

	content := `\documentclass{article}
\title{Quantum Mechanics Introduction}
\author{Richard Feynman}
\date{1965}
\begin{document}
\maketitle

\section{Introduction}
This is a \textbf{bold introduction} with \textit{italic text} and \underline{underlined text}.

\begin{center}
Centered poem or quotation
\end{center}

\section{Core Principles}
Here are the principles:
\begin{itemize}
\item Superposition
\item Entanglement
\end{itemize}

\end{document}`

	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("write tex: %v", err)
	}

	parser := NewParser()
	meta, err := parser.ParseMetadata(path)
	if err != nil {
		t.Fatalf("ParseMetadata: %v", err)
	}
	if meta.Title != "Quantum Mechanics Introduction" {
		t.Fatalf("title = %q, want Quantum Mechanics Introduction", meta.Title)
	}
	if meta.Author != "Richard Feynman" {
		t.Fatalf("author = %q, want Richard Feynman", meta.Author)
	}

	spine, err := parser.ParseSpine(path)
	if err != nil || len(spine) < 2 {
		t.Fatalf("ParseSpine expected >=2 sections, got %d (err: %v)", len(spine), err)
	}

	sec1, err := parser.GetChapterContent(path, spine[0].ContentPath)
	if err != nil {
		t.Fatalf("GetChapterContent sec 0: %v", err)
	}

	if !strings.Contains(sec1, "<b>bold introduction</b>") || !strings.Contains(sec1, "<i>italic text</i>") {
		t.Errorf("expected formatted text in sec1, got: %s", sec1)
	}
	if !strings.Contains(sec1, `<div align="center">`) {
		t.Errorf("expected centered div in sec1, got: %s", sec1)
	}
}

func TestTeXParserWithImagesAndFigures(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "paper_with_images.tex")
	imgPath := filepath.Join(dir, "chart.png")
	if err := os.WriteFile(imgPath, []byte("fake-image-png-data"), 0600); err != nil {
		t.Fatalf("write img: %v", err)
	}

	content := `\documentclass{article}
\title{Physics Paper}
\author{Marie Curie}
\begin{document}
\section{Experimental Setup}
Here is the experimental setup:
\begin{figure}
  \includegraphics{chart.png}
  \caption{Decay curve measurement}
\end{figure}

And standalone diagram:
\includegraphics[width=0.8\textwidth]{diagram.jpg}
\end{document}`

	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("write tex: %v", err)
	}

	parser := NewParser()
	images, err := parser.ListImages(path)
	if err != nil {
		t.Fatalf("ListImages: %v", err)
	}
	if len(images) == 0 || images[0] != "chart.png" {
		t.Errorf("expected chart.png in ListImages, got: %v", images)
	}

	asset, err := parser.GetAsset(path, "chart.png")
	if err != nil {
		t.Fatalf("GetAsset: %v", err)
	}
	if string(asset) != "fake-image-png-data" {
		t.Errorf("got asset data %q, want fake-image-png-data", string(asset))
	}

	spine, err := parser.ParseSpine(path)
	if err != nil || len(spine) == 0 {
		t.Fatalf("ParseSpine: %v", err)
	}

	secContent, err := parser.GetChapterContent(path, spine[0].ContentPath)
	if err != nil {
		t.Fatalf("GetChapterContent: %v", err)
	}

	if !strings.Contains(secContent, "<figure") || !strings.Contains(secContent, "chart.png") || !strings.Contains(secContent, "Decay curve measurement</figcaption>") {
		t.Errorf("expected figure with caption in HTML, got: %s", secContent)
	}
	if !strings.Contains(secContent, "diagram.jpg") {
		t.Errorf("expected diagram.jpg in HTML, got: %s", secContent)
	}
}

func TestTeXAdvancedConstructsCommentsTablesAndSecurity(t *testing.T) {
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "main.tex")
	subPath := filepath.Join(dir, "appendix.tex")
	if err := os.WriteFile(subPath, []byte(`\section{Appendix}
Included chapter with accent caf\'e and 100\% match.`), 0o600); err != nil {
		t.Fatal(err)
	}

	content := `\documentclass{article}
\title{Deep \textbf{LaTeX} Study}
\author{Alan Turing}
\begin{document}
% This full-line comment must vanish
\begin{abstract}
Short summary with \href{https://example.org}{Example Link} and \href{javascript:alert(1)}{Evil}.
\end{abstract}
\section{Analysis}
Value is 50\% complete. % inline comment hidden
\begin{tabular}{ll}
Metric & Score \\ \hline
Alpha & 98 \\
\end{tabular}
\begin{verbatim}
if x < 100 { % literal comment kept }
\end{verbatim}
\begin{description}
\item[Key] Value explanation
\end{description}
\input{../outside.tex}
\input{appendix}
\end{document}`
	if err := os.WriteFile(mainPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	p := NewParser()
	meta, err := p.ParseMetadata(mainPath)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "Deep LaTeX Study" {
		t.Fatalf("Title = %q, want 'Deep LaTeX Study' (nested braces)", meta.Title)
	}
	if meta.Description == "" || !strings.Contains(meta.Description, "Short summary") {
		t.Fatalf("expected abstract description, got %q", meta.Description)
	}

	book, err := p.ParseBook(mainPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(book.Chapters) < 3 {
		t.Fatalf("expected >= 3 chapters (abstract, Analysis, Appendix), got %d", len(book.Chapters))
	}
	combined := ""
	for _, ch := range book.Chapters {
		combined += ch.Content
	}
	if strings.Contains(combined, "full-line comment must vanish") || strings.Contains(combined, "inline comment hidden") {
		t.Fatalf("comments were not stripped: %s", combined)
	}
	if strings.Contains(combined, "javascript:") {
		t.Fatalf("unsafe javascript: href leaked: %s", combined)
	}
	for _, want := range []string{"<table", "<th>Metric</th>", "<td>Alpha</td>", "50%", "100%", "café", `<pre><code>`, `literal comment kept`, `<dl>`, `<dt><b>Key</b></dt>`, `<a href="https://example.org"`, "Example Link"} {
		if !strings.Contains(combined, want) {
			t.Fatalf("missing %q in TeX HTML output:\n%s", want, combined)
		}
	}

	// Real sample_file/sample-4.tex check
	sampleTex := filepath.Join("..", "..", "..", "sample_file", "sample-4.tex")
	if _, serr := os.Stat(sampleTex); serr == nil {
		sb, err := p.ParseBook(sampleTex)
		if err != nil {
			t.Fatal(err)
		}
		if sb.Metadata.Title != "Sample 4" || !strings.Contains(sb.Chapters[0].Content, "<p>This is the content of sample LaTeX file 4.</p>") {
			t.Fatalf("unexpected sample-4.tex result: meta=%+v ch0=%q", sb.Metadata, sb.Chapters[0].Content)
		}
	}
}
