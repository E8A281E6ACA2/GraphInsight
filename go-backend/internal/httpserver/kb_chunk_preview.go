package httpserver

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	chunkPreviewMaxBodyBytes   = 256 * 1024 // 256 KB
	chunkPreviewMinSize        = 64
	chunkPreviewMaxSize        = 4096
	chunkPreviewDefaultSize    = 512
	chunkPreviewMaxRegexRunes  = 256
)

var (
	errInvalidChunkPreviewInput = errors.New("invalid chunk preview input")
	reParagraphSeparator        = regexp.MustCompile(`\r?\n[ \t]*\r?\n+`)
	reMarkdownHeadingLine       = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*$`)
)

type ChunkPreviewRequest struct {
	Text         string `json:"text"`
	Strategy     string `json:"strategy"`
	ChunkSize    *int   `json:"chunk_size,omitempty"`
	ChunkOverlap *int   `json:"chunk_overlap,omitempty"`
	RegexPattern string `json:"regex_pattern,omitempty"`
}

type PreviewChunkItem struct {
	Index        int    `json:"index"`
	StartRune    int    `json:"start_rune"`
	EndRune      int    `json:"end_rune"`
	CharCount    int    `json:"char_count"`
	OverlapChars int    `json:"overlap_chars"`
	Text         string `json:"text"`
}

type ChunkPreviewResponse struct {
	Strategy     string             `json:"strategy"`
	ChunkSize    int                `json:"chunk_size"`
	ChunkOverlap int                `json:"chunk_overlap"`
	TotalChunks  int                `json:"total_chunks"`
	Chunks       []PreviewChunkItem `json:"chunks"`
}

func validateAndNormalizeChunkPreview(req ChunkPreviewRequest) (strategy string, chunkSize int, chunkOverlap int, re *regexp.Regexp, err error) {
	strategy = strings.ToLower(strings.TrimSpace(req.Strategy))
	if strategy == "" {
		strategy = "fixed"
	}
	switch strategy {
	case "fixed", "paragraph", "markdown", "regex":
	default:
		return "", 0, 0, nil, fmt.Errorf("%w: strategy must be one of fixed, paragraph, markdown, regex", errInvalidChunkPreviewInput)
	}

	chunkSize = chunkPreviewDefaultSize
	if req.ChunkSize != nil {
		chunkSize = *req.ChunkSize
	}
	if chunkSize < chunkPreviewMinSize || chunkSize > chunkPreviewMaxSize {
		return "", 0, 0, nil, fmt.Errorf("%w: chunk_size must be between %d and %d", errInvalidChunkPreviewInput, chunkPreviewMinSize, chunkPreviewMaxSize)
	}

	chunkOverlap = 0
	if req.ChunkOverlap != nil {
		chunkOverlap = *req.ChunkOverlap
	}
	if chunkOverlap < 0 || chunkOverlap >= chunkSize {
		return "", 0, 0, nil, fmt.Errorf("%w: chunk_overlap must satisfy 0 <= chunk_overlap < chunk_size", errInvalidChunkPreviewInput)
	}

	if strategy == "regex" {
		pattern := strings.TrimSpace(req.RegexPattern)
		if pattern == "" {
			return "", 0, 0, nil, fmt.Errorf("%w: regex_pattern is required for regex strategy", errInvalidChunkPreviewInput)
		}
		if utf8.RuneCountInString(pattern) > chunkPreviewMaxRegexRunes {
			return "", 0, 0, nil, fmt.Errorf("%w: regex_pattern exceeds %d runes", errInvalidChunkPreviewInput, chunkPreviewMaxRegexRunes)
		}
		compiled, compErr := regexp.Compile(pattern)
		if compErr != nil {
			return "", 0, 0, nil, fmt.Errorf("%w: invalid regex_pattern: %v", errInvalidChunkPreviewInput, compErr)
		}
		if compiled.MatchString("") {
			return "", 0, 0, nil, fmt.Errorf("%w: regex_pattern must not match empty string", errInvalidChunkPreviewInput)
		}
		re = compiled
	}
	return strategy, chunkSize, chunkOverlap, re, nil
}

func BuildPreviewChunks(req ChunkPreviewRequest) (ChunkPreviewResponse, error) {
	strategy, chunkSize, chunkOverlap, re, err := validateAndNormalizeChunkPreview(req)
	if err != nil {
		return ChunkPreviewResponse{}, err
	}

	if strings.TrimSpace(req.Text) == "" {
		return ChunkPreviewResponse{
			Strategy:     strategy,
			ChunkSize:    chunkSize,
			ChunkOverlap: chunkOverlap,
			TotalChunks:  0,
			Chunks:       []PreviewChunkItem{},
		}, nil
	}

	var chunks []PreviewChunkItem
	switch strategy {
	case "fixed":
		chunks = splitFixedRunes(req.Text, 0, chunkSize, chunkOverlap)
	case "paragraph":
		chunks = splitByDelimiterSpans(req.Text, reParagraphSeparator, chunkSize, chunkOverlap)
	case "markdown":
		chunks = splitMarkdownSections(req.Text, chunkSize, chunkOverlap)
	case "regex":
		chunks = splitByDelimiterSpans(req.Text, re, chunkSize, chunkOverlap)
	}
	for i := range chunks {
		chunks[i].Index = i
	}
	return ChunkPreviewResponse{
		Strategy:     strategy,
		ChunkSize:    chunkSize,
		ChunkOverlap: chunkOverlap,
		TotalChunks:  len(chunks),
		Chunks:       chunks,
	}, nil
}

func splitFixedRunes(text string, baseRuneOffset int, chunkSize int, chunkOverlap int) []PreviewChunkItem {
	runes := []rune(text)
	total := len(runes)
	if total == 0 {
		return []PreviewChunkItem{}
	}
	step := chunkSize - chunkOverlap
	if step < 1 {
		step = 1
	}
	out := make([]PreviewChunkItem, 0, (total/step)+1)
	for start := 0; start < total; start += step {
		end := start + chunkSize
		if end > total {
			end = total
		}
		overlap := 0
		if len(out) > 0 && chunkOverlap > 0 {
			overlap = chunkOverlap
			if overlap > (end - start) {
				overlap = end - start
			}
		}
		chunkText := string(runes[start:end])
		out = append(out, PreviewChunkItem{
			StartRune:    baseRuneOffset + start,
			EndRune:      baseRuneOffset + end,
			CharCount:    end - start,
			OverlapChars: overlap,
			Text:         chunkText,
		})
		if end == total {
			break
		}
	}
	return out
}

type textSegment struct {
	startRune int
	endRune   int
	text      string
}

func collectDelimiterSegments(text string, sep *regexp.Regexp) []textSegment {
	matches := sep.FindAllStringIndex(text, -1)
	segments := make([]textSegment, 0, len(matches)+1)
	cursorByte := 0
	cursorRune := 0
	appendSlice := func(sByte, eByte int) {
		raw := text[sByte:eByte]
		trimmed := strings.TrimSpace(raw)
		if trimmed != "" {
			leadTrim := strings.TrimLeft(raw, " \t\r\n")
			leadSpaceRunes := utf8.RuneCountInString(raw) - utf8.RuneCountInString(leadTrim)
			trimRunes := utf8.RuneCountInString(trimmed)
			sRune := cursorRune + leadSpaceRunes
			segments = append(segments, textSegment{
				startRune: sRune,
				endRune:   sRune + trimRunes,
				text:      trimmed,
			})
		}
		cursorRune += utf8.RuneCountInString(raw)
	}
	for _, m := range matches {
		if m[0] > cursorByte {
			appendSlice(cursorByte, m[0])
		}
		cursorRune += utf8.RuneCountInString(text[m[0]:m[1]])
		cursorByte = m[1]
	}
	if cursorByte < len(text) {
		appendSlice(cursorByte, len(text))
	}
	return segments
}

func splitByDelimiterSpans(text string, sep *regexp.Regexp, chunkSize int, chunkOverlap int) []PreviewChunkItem {
	segments := collectDelimiterSegments(text, sep)
	if len(segments) == 0 {
		return []PreviewChunkItem{}
	}
	return packSegmentsWithOverlap(segments, "", chunkSize, chunkOverlap)
}

func packSegmentsWithOverlap(segments []textSegment, prefix string, chunkSize int, chunkOverlap int) []PreviewChunkItem {
	out := make([]PreviewChunkItem, 0, len(segments))
	prefixRunes := utf8.RuneCountInString(prefix)
	effectiveLimit := chunkSize
	if prefixRunes > 0 {
		if prefixRunes >= chunkSize-16 {
			// Cap oversized heading prefix so content always fits.
			prefixRunes = 0
			prefix = ""
		} else {
			effectiveLimit = chunkSize - prefixRunes
		}
	}

	var buf strings.Builder
	bufStart := -1
	bufEnd := 0
	prevOverlapChars := 0
	carryText := ""
	carryRunes := 0

	flush := func() {
		body := strings.TrimSpace(buf.String())
		if body == "" {
			buf.Reset()
			bufStart = -1
			return
		}
		fullText := prefix + body
		charCount := utf8.RuneCountInString(fullText)
		out = append(out, PreviewChunkItem{
			StartRune:    bufStart,
			EndRune:      bufEnd,
			CharCount:    charCount,
			OverlapChars: prevOverlapChars,
			Text:         fullText,
		})
		if chunkOverlap > 0 {
			bodyRunes := []rune(body)
			take := chunkOverlap
			if take > len(bodyRunes) {
				take = len(bodyRunes)
			}
			carryText = string(bodyRunes[len(bodyRunes)-take:])
			carryRunes = take
		} else {
			carryText = ""
			carryRunes = 0
		}
		buf.Reset()
		bufStart = -1
	}

	for _, seg := range segments {
		segRunes := utf8.RuneCountInString(seg.text)
		if segRunes > effectiveLimit {
			flush()
			sub := splitFixedRunes(seg.text, seg.startRune, effectiveLimit, chunkOverlap)
			for i := range sub {
				if prefix != "" {
					sub[i].Text = prefix + sub[i].Text
					sub[i].CharCount = utf8.RuneCountInString(sub[i].Text)
				}
				if i == 0 && len(out) > 0 && prevOverlapChars == 0 {
					sub[i].OverlapChars = 0
				}
				out = append(out, sub[i])
			}
			carryText = ""
			carryRunes = 0
			prevOverlapChars = 0
			continue
		}

		currentLen := utf8.RuneCountInString(buf.String())
		sepLen := 0
		if currentLen > 0 {
			sepLen = 2 // "\n\n"
		}
		if currentLen > 0 && currentLen+sepLen+segRunes > effectiveLimit {
			flush()
			currentLen = 0
			sepLen = 0
		}

		if bufStart == -1 {
			if carryRunes > 0 && carryRunes+2+segRunes <= effectiveLimit {
				buf.WriteString(carryText)
				buf.WriteString("\n\n")
				prevOverlapChars = carryRunes
				bufStart = seg.startRune - carryRunes
				if bufStart < 0 {
					bufStart = seg.startRune
				}
			} else {
				prevOverlapChars = 0
				bufStart = seg.startRune
			}
		} else {
			buf.WriteString("\n\n")
		}
		buf.WriteString(seg.text)
		bufEnd = seg.endRune
	}
	flush()
	return out
}

func splitMarkdownSections(text string, chunkSize int, chunkOverlap int) []PreviewChunkItem {
	lines := strings.Split(text, "\n")
	headingStack := make([]string, 7) // levels 1..6

	type mdSection struct {
		prefix    string
		startRune int
		body      string
	}

	sections := make([]mdSection, 0)
	var curBody strings.Builder
	curPrefix := ""
	curStartRune := 0
	runningRune := 0

	flushSection := func() {
		trimmed := strings.TrimSpace(curBody.String())
		if trimmed != "" {
			sections = append(sections, mdSection{
				prefix:    curPrefix,
				startRune: curStartRune,
				body:      trimmed,
			})
		}
		curBody.Reset()
	}

	buildBreadcrumb := func() string {
		parts := make([]string, 0, 6)
		for lvl := 1; lvl <= 6; lvl++ {
			if headingStack[lvl] != "" {
				parts = append(parts, headingStack[lvl])
			}
		}
		if len(parts) == 0 {
			return ""
		}
		return strings.Join(parts, "\n") + "\n"
	}

	for idx, rawLine := range lines {
		lineNoCR := strings.TrimSuffix(rawLine, "\r")
		lineRuneLen := utf8.RuneCountInString(rawLine)
		if idx < len(lines)-1 {
			lineRuneLen++ // '\n'
		}
		if m := reMarkdownHeadingLine.FindStringSubmatch(lineNoCR); len(m) == 3 {
			flushSection()
			lvl := len(m[1])
			headingStack[lvl] = strings.TrimSpace(lineNoCR)
			for sub := lvl + 1; sub <= 6; sub++ {
				headingStack[sub] = ""
			}
			curPrefix = buildBreadcrumb()
			curStartRune = runningRune + lineRuneLen
		} else {
			if curBody.Len() == 0 && strings.TrimSpace(lineNoCR) != "" && curStartRune == 0 && runningRune > 0 {
				curStartRune = runningRune
			}
			if curBody.Len() > 0 {
				curBody.WriteByte('\n')
			}
			curBody.WriteString(lineNoCR)
		}
		runningRune += lineRuneLen
	}
	flushSection()

	if len(sections) == 0 {
		return splitFixedRunes(text, 0, chunkSize, chunkOverlap)
	}

	out := make([]PreviewChunkItem, 0, len(sections))
	for _, sec := range sections {
		segs := collectDelimiterSegments(sec.body, reParagraphSeparator)
		for i := range segs {
			segs[i].startRune += sec.startRune
			segs[i].endRune += sec.startRune
		}
		packed := packSegmentsWithOverlap(segs, sec.prefix, chunkSize, chunkOverlap)
		out = append(out, packed...)
	}
	return out
}
