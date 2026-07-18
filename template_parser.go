package goejs

import "strings"

// segMode classifies a parsed segment of an EJS template.
type segMode int

const (
	segText    segMode = iota // literal text between tags
	segEval                   // <% ... %>   run as statement(s), no output
	segEscaped                // <%= ... %>  output, HTML-escaped
	segRaw                    // <%- ... %>  output, unescaped
	segComment                // <%# ... %>  discarded
)

// segment is one unit of a parsed template.
type segment struct {
	mode segMode
	text string

	slurpBefore bool // <%_
	slurpAfter  bool // _%>
	trimNewline bool // -%>

	line int
}

// parseTemplate tokenizes src into segments according to the delimiters in opts.
func parseTemplate(src string, opts *Options) ([]segment, error) {
	open := opts.open()
	closeTag := opts.close()
	delim := opts.Delimiter

	litOpen := open + delim      // "<%%"
	litClose := delim + closeTag // "%%>"

	var segs []segment
	var lit strings.Builder
	line := 1
	litLine := 1

	flushLiteral := func() {
		if lit.Len() > 0 {
			segs = append(segs, segment{mode: segText, text: lit.String(), line: litLine})
			lit.Reset()
		}
		litLine = line
	}

	i := 0
	n := len(src)
	for i < n {
		if strings.HasPrefix(src[i:], litOpen) {
			lit.WriteString(open)
			i += len(litOpen)
			continue
		}
		if strings.HasPrefix(src[i:], litClose) {
			lit.WriteString(closeTag)
			i += len(litClose)
			continue
		}
		if strings.HasPrefix(src[i:], open) {
			flushLiteral()
			seg, consumed, err := parseTagSegment(src, i, line, open, closeTag, litClose)
			if err != nil {
				return nil, err
			}
			line += strings.Count(src[i:i+consumed], "\n")
			i += consumed
			litLine = line
			if seg.mode != segComment {
				segs = append(segs, seg)
			}
			continue
		}
		c := src[i]
		if c == '\n' {
			line++
		}
		lit.WriteByte(c)
		i++
	}
	flushLiteral()

	applyWhitespaceControl(segs, opts)
	return segs, nil
}

func parseTagSegment(src string, start, line int, open, closeTag, litClose string) (segment, int, error) {
	pos := start + len(open)
	seg := segment{line: line}

	if pos < len(src) {
		switch src[pos] {
		case '=':
			seg.mode = segEscaped
			pos++
		case '-':
			seg.mode = segRaw
			pos++
		case '#':
			seg.mode = segComment
			pos++
		case '_':
			seg.slurpBefore = true
			seg.mode = segEval
			pos++
		default:
			seg.mode = segEval
		}
	} else {
		seg.mode = segEval
	}

	bodyStart := pos
	for pos < len(src) {
		if strings.HasPrefix(src[pos:], litClose) {
			pos += len(litClose)
			continue
		}
		if strings.HasPrefix(src[pos:], "_"+closeTag) {
			seg.slurpAfter = true
			seg.text = src[bodyStart:pos]
			end := pos + len("_"+closeTag)
			return seg, end - start, nil
		}
		if strings.HasPrefix(src[pos:], "-"+closeTag) {
			seg.trimNewline = true
			seg.text = src[bodyStart:pos]
			end := pos + len("-"+closeTag)
			return seg, end - start, nil
		}
		if strings.HasPrefix(src[pos:], closeTag) {
			seg.text = src[bodyStart:pos]
			end := pos + len(closeTag)
			return seg, end - start, nil
		}
		pos++
	}

	return seg, 0, &SyntaxError{
		Msg:  "could not find matching close delimiter " + closeTag,
		Line: line,
	}
}

func applyWhitespaceControl(segs []segment, opts *Options) {
	for idx := range segs {
		s := &segs[idx]
		if s.mode == segText {
			continue
		}
		// EJS semantics: <%_ strips only spaces/tabs before the tag (the
		// preceding newline survives); _%> strips spaces/tabs plus at most one
		// newline after the tag.
		if s.slurpBefore && idx > 0 && segs[idx-1].mode == segText {
			segs[idx-1].text = strings.TrimRight(segs[idx-1].text, " \t")
		}
		if s.slurpAfter && idx+1 < len(segs) && segs[idx+1].mode == segText {
			segs[idx+1].text = trimOneNewline(strings.TrimLeft(segs[idx+1].text, " \t"))
		}
		if s.trimNewline && idx+1 < len(segs) && segs[idx+1].mode == segText {
			segs[idx+1].text = trimOneNewline(segs[idx+1].text)
		}
	}

	if opts.RmWhitespace {
		for idx := range segs {
			if segs[idx].mode == segText {
				segs[idx].text = rmWhitespace(segs[idx].text)
			}
		}
	}
}

func trimOneNewline(s string) string {
	if strings.HasPrefix(s, "\r\n") {
		return s[2:]
	}
	if strings.HasPrefix(s, "\n") {
		return s[1:]
	}
	return s
}

func rmWhitespace(s string) string {
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		lines[i] = strings.TrimRight(strings.TrimLeft(ln, " \t"), " \t\r")
	}
	return strings.Join(lines, "\n")
}
