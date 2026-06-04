package wasm_png

//
//import (
//	"bytes"
//	"image"
//	"image/color"
//	"image/png"
//	"syscall/js"
//)
//
//// 中位数切分颜色量化器
//type ColorQuantizer struct{}
//
//func (q ColorQuantizer) vboxFromColors(colors [][3]uint8) *vbox {
//	if len(colors) == 0 {
//		return nil
//	}
//	v := &vbox{colors: colors, minR: 255, minG: 255, minB: 255}
//	for _, c := range colors {
//		if c[0] < v.minR {
//			v.minR = c[0]
//		}
//		if c[0] > v.maxR {
//			v.maxR = c[0]
//		}
//		if c[1] < v.minG {
//			v.minG = c[1]
//		}
//		if c[1] > v.maxG {
//			v.maxG = c[1]
//		}
//		if c[2] < v.minB {
//			v.minB = c[2]
//		}
//		if c[2] > v.maxB {
//			v.maxB = c[2]
//		}
//	}
//	v.volume = int(v.maxR-v.minR) * int(v.maxG-v.minG) * int(v.maxB-v.minB)
//	return v
//}
//
//type vbox struct {
//	colors     [][3]uint8
//	minR, maxR uint8
//	minG, maxG uint8
//	minB, maxB uint8
//	volume     int
//}
//
//func (q ColorQuantizer) medianCut(v *vbox) (*vbox, *vbox) {
//	colors := v.colors
//	if len(colors) <= 1 {
//		return v, nil
//	}
//
//	rRange := int(v.maxR - v.minR)
//	gRange := int(v.maxG - v.minG)
//	bRange := int(v.maxB - v.minB)
//
//	channel := 0
//	if gRange >= rRange && gRange >= bRange {
//		channel = 1
//	}
//	if bRange >= rRange && bRange >= gRange {
//		channel = 2
//	}
//
//	// 按通道排序
//	for i := 0; i < len(colors)-1; i++ {
//		for j := i + 1; j < len(colors); j++ {
//			if colors[i][channel] > colors[j][channel] {
//				colors[i], colors[j] = colors[j], colors[i]
//			}
//		}
//	}
//
//	medianIdx := len(colors) / 2
//	leftColors := colors[:medianIdx]
//	rightColors := colors[medianIdx:]
//
//	if len(leftColors) == 0 || len(rightColors) == 0 {
//		return v, nil
//	}
//
//	return q.vboxFromColors(leftColors), q.vboxFromColors(rightColors)
//}
//
//func (q ColorQuantizer) quantize(colors [][3]uint8, maxColors int) [][3]uint8 {
//	if len(colors) == 0 {
//		return [][3]uint8{}
//	}
//	if len(colors) <= maxColors {
//		// 去重
//		seen := make(map[[3]uint8]bool)
//		unique := make([][3]uint8, 0)
//		for _, c := range colors {
//			if !seen[c] {
//				seen[c] = true
//				unique = append(unique, c)
//			}
//		}
//		return unique
//	}
//
//	vbox := q.vboxFromColors(colors)
//	queue := []*vbox{vbox}
//
//	for len(queue) < maxColors && len(queue) > 0 {
//		// 找体积最大的
//		maxIdx := 0
//		for i := 1; i < len(queue); i++ {
//			if queue[i].volume > queue[maxIdx].volume {
//				maxIdx = i
//			}
//		}
//		largest := queue[maxIdx]
//		queue = append(queue[:maxIdx], queue[maxIdx+1:]...)
//
//		left, right := q.medianCut(largest)
//		if right != nil && len(right.colors) > 0 {
//			queue = append(queue, left, right)
//		} else if left != nil {
//			queue = append(queue, left)
//			break
//		}
//	}
//
//	// 计算平均颜色
//	palette := make([][3]uint8, 0, len(queue))
//	for _, box := range queue {
//		if len(box.colors) == 0 {
//			continue
//		}
//		var sumR, sumG, sumB int
//		for _, c := range box.colors {
//			sumR += int(c[0])
//			sumG += int(c[1])
//			sumB += int(c[2])
//		}
//		n := len(box.colors)
//		palette = append(palette, [3]uint8{
//			uint8(sumR / n),
//			uint8(sumG / n),
//			uint8(sumB / n),
//		})
//	}
//	return palette
//}
//
//// 压缩函数 - 供 JS 调用
//func compressPNG(this js.Value, args []js.Value) interface{} {
//	if len(args) < 1 {
//		return "参数不足"
//	}
//
//	// 接收 JS 传入的 Uint8Array
//	dataBytes := make([]byte, args[0].Length())
//	js.CopyBytesToGo(dataBytes, args[0])
//
//	// 解码 PNG
//	img, err := png.Decode(bytes.NewReader(dataBytes))
//	if err != nil {
//		return "解码失败: " + err.Error()
//	}
//
//	bounds := img.Bounds()
//	width, height := bounds.Dx(), bounds.Dy()
//
//	// 转换为 RGBA
//	rgba := image.NewRGBA(bounds)
//	for y := 0; y < height; y++ {
//		for x := 0; x < width; x++ {
//			rgba.Set(x, y, img.At(x, y))
//		}
//	}
//	pixels := rgba.Pix
//
//	// 步骤1: 透明度二值化 (阈值128)
//	for i := 3; i < len(pixels); i += 4 {
//		if pixels[i] >= 128 {
//			pixels[i] = 255
//		} else {
//			pixels[i] = 0
//		}
//	}
//
//	// 步骤2: 收集不透明像素颜色
//	opaqueColors := make([][3]uint8, 0)
//	for i := 0; i < width*height; i++ {
//		offset := i * 4
//		if pixels[offset+3] == 255 {
//			opaqueColors = append(opaqueColors, [3]uint8{
//				pixels[offset], pixels[offset+1], pixels[offset+2],
//			})
//		}
//	}
//
//	// 步骤3: 颜色量化
//	quantizer := ColorQuantizer{}
//	var paletteRGB [][3]uint8
//	if len(opaqueColors) > 0 {
//		maxColors := 255
//		if len(opaqueColors) < maxColors {
//			maxColors = len(opaqueColors)
//		}
//		paletteRGB = quantizer.quantize(opaqueColors, maxColors)
//	}
//
//	// 步骤4: 构建完整调色板 (索引0 = 透明)
//	fullPalette := make(color.Palette, len(paletteRGB)+1)
//	fullPalette[0] = color.RGBA{0, 0, 0, 0}
//	for i, c := range paletteRGB {
//		fullPalette[i+1] = color.RGBA{c[0], c[1], c[2], 255}
//	}
//
//	// 步骤5: 创建索引图像
//	indexedImg := image.NewPaletted(image.Rect(0, 0, width, height), fullPalette)
//	for i := 0; i < width*height; i++ {
//		offset := i * 4
//		if pixels[offset+3] == 0 {
//			indexedImg.SetColorIndex(i/width, i%width, 0)
//		} else {
//			r, g, b := pixels[offset], pixels[offset+1], pixels[offset+2]
//			// 找最近颜色
//			bestIdx := 0
//			minDist := int(^uint(0) >> 1)
//			for j, c := range paletteRGB {
//				dr := int(r) - int(c[0])
//				dg := int(g) - int(c[1])
//				db := int(b) - int(c[2])
//				dist := dr*dr + dg*dg + db*db
//				if dist < minDist {
//					minDist = dist
//					bestIdx = j + 1
//				}
//			}
//			indexedImg.SetColorIndex(i/width, i%width, uint8(bestIdx))
//		}
//	}
//
//	// 步骤6: 编码为 PNG (最高压缩级别)
//	var buf bytes.Buffer
//	encoder := &png.Encoder{
//		CompressionLevel: png.BestCompression, // DEFLATE level 9
//	}
//	if err := encoder.Encode(&buf, indexedImg); err != nil {
//		return "编码失败: " + err.Error()
//	}
//
//	// 返回 Uint8Array 给 JS
//	result := js.Global().Get("Uint8Array").New(len(buf.Bytes()))
//	js.CopyBytesToJS(result, buf.Bytes())
//	return result
//}
//
//func Do() {
//	c := make(chan struct{}, 0)
//	js.Global().Set("compressPNG", js.FuncOf(compressPNG))
//	<-c
//}
