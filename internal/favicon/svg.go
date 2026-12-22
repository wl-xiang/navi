package favicon

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

const svgNamespace = "http://www.w3.org/2000/svg"

var allowedElements = map[string]bool{"svg": true, "g": true, "path": true, "circle": true, "ellipse": true, "rect": true, "line": true, "polyline": true, "polygon": true, "defs": true, "linearGradient": true, "radialGradient": true, "stop": true, "clipPath": true}
var allowedAttributes = map[string]bool{"xmlns": true, "viewBox": true, "width": true, "height": true, "fill": true, "fill-rule": true, "fill-opacity": true, "stroke": true, "stroke-width": true, "stroke-linecap": true, "stroke-linejoin": true, "stroke-opacity": true, "opacity": true, "d": true, "cx": true, "cy": true, "r": true, "rx": true, "ry": true, "x": true, "y": true, "x1": true, "y1": true, "x2": true, "y2": true, "points": true, "transform": true, "gradientUnits": true, "gradientTransform": true, "offset": true, "stop-color": true, "stop-opacity": true, "clipPathUnits": true, "clip-rule": true, "id": true}

func SanitizeSVG(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data) > 256*1024 {
		return nil, fmt.Errorf("SVG 不能为空且不能超过 256 KB")
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var output bytes.Buffer
	encoder := xml.NewEncoder(&output)
	elements := 0
	skipDepth := 0
	root := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("SVG 解析失败")
		}
		switch t := token.(type) {
		case xml.StartElement:
			name := t.Name.Local
			if skipDepth > 0 {
				skipDepth++
				continue
			}
			if !allowedElements[name] {
				skipDepth = 1
				continue
			}
			elements++
			if elements > 1000 {
				return nil, fmt.Errorf("SVG 元素超过 1000 个")
			}
			if name == "svg" {
				root = true
			}
			attrs := make([]xml.Attr, 0, len(t.Attr))
			hasXMLNS := false
			for _, a := range t.Attr {
				key := a.Name.Local
				// 默认命名空间声明不能按普通属性过滤：它的值天然是 http://www.w3.org/2000/svg，
				// 一旦丢失，浏览器不会把输出当 SVG 渲染。
				if key == "xmlns" {
					if strings.TrimSpace(a.Value) == svgNamespace {
						attrs = append(attrs, xml.Attr{Name: xml.Name{Local: "xmlns"}, Value: a.Value})
						hasXMLNS = true
					}
					continue
				}
				if !allowedAttributes[key] || strings.HasPrefix(strings.ToLower(key), "on") {
					continue
				}
				if strings.Contains(strings.ToLower(a.Value), "javascript:") || strings.Contains(strings.ToLower(a.Value), "http://") || strings.Contains(strings.ToLower(a.Value), "https://") {
					continue
				}
				attrs = append(attrs, xml.Attr{Name: xml.Name{Local: key}, Value: a.Value})
			}
			if name == "svg" && !hasXMLNS {
				attrs = append(attrs, xml.Attr{Name: xml.Name{Local: "xmlns"}, Value: svgNamespace})
			}
			t.Attr = attrs
			t.Name = xml.Name{Local: name}
			if err = encoder.EncodeToken(t); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if skipDepth > 0 {
				skipDepth--
				continue
			}
			if !allowedElements[t.Name.Local] {
				continue
			}
			t.Name = xml.Name{Local: t.Name.Local}
			if err = encoder.EncodeToken(t); err != nil {
				return nil, err
			}
		case xml.CharData:
			if skipDepth == 0 {
				if err = encoder.EncodeToken(t); err != nil {
					return nil, err
				}
			}
		}
	}
	if flushErr := encoder.Flush(); flushErr != nil || !root {
		return nil, fmt.Errorf("不是有效 SVG")
	}
	return output.Bytes(), nil
}
