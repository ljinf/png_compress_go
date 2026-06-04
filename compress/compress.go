package compress

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"sort"
)

// ColorQuantizer 中位数切分颜色量化器
type ColorQuantizer struct {
	colors    [][3]uint8
	maxColors int
}

// VBox 表示颜色空间中的一个立方体区域
type VBox struct {
	colors [][3]uint8
	minR   uint8
	maxR   uint8
	minG   uint8
	maxG   uint8
	minB   uint8
	maxB   uint8
	volume int
	count  int
}

// NewVBoxFromColors 从颜色列表创建VBox
func NewVBoxFromColors(colors [][3]uint8) *VBox {
	if len(colors) == 0 {
		return &VBox{colors: colors}
	}

	vbox := &VBox{
		colors: colors,
		minR:   255, maxR: 0,
		minG: 255, maxG: 0,
		minB: 255, maxB: 0,
		count: len(colors),
	}

	for _, c := range colors {
		if c[0] < vbox.minR {
			vbox.minR = c[0]
		}
		if c[0] > vbox.maxR {
			vbox.maxR = c[0]
		}
		if c[1] < vbox.minG {
			vbox.minG = c[1]
		}
		if c[1] > vbox.maxG {
			vbox.maxG = c[1]
		}
		if c[2] < vbox.minB {
			vbox.minB = c[2]
		}
		if c[2] > vbox.maxB {
			vbox.maxB = c[2]
		}
	}

	vbox.volume = int(vbox.maxR-vbox.minR) * int(vbox.maxG-vbox.minG) * int(vbox.maxB-vbox.minB)
	return vbox
}

// MedianCut 执行中位数切分
func (v *VBox) MedianCut() (*VBox, *VBox) {
	if len(v.colors) <= 1 {
		return v, nil
	}

	// 找出最大的颜色范围
	rRange := int(v.maxR - v.minR)
	gRange := int(v.maxG - v.minG)
	bRange := int(v.maxB - v.minB)

	channel := 0 // 0:R, 1:G, 2:B
	if gRange >= rRange && gRange >= bRange {
		channel = 1
	}
	if bRange >= rRange && bRange >= gRange {
		channel = 2
	}

	// 根据通道排序
	sort.Slice(v.colors, func(i, j int) bool {
		return v.colors[i][channel] < v.colors[j][channel]
	})

	medianIndex := len(v.colors) / 2
	leftColors := v.colors[:medianIndex]
	rightColors := v.colors[medianIndex:]

	if len(leftColors) == 0 || len(rightColors) == 0 {
		return v, nil
	}

	return NewVBoxFromColors(leftColors), NewVBoxFromColors(rightColors)
}

// Quantize 执行颜色量化
func Quantize(colors [][3]uint8, maxColors int) [][3]uint8 {
	if len(colors) == 0 {
		return [][3]uint8{}
	}
	if len(colors) <= maxColors {
		return colors
	}

	vbox := NewVBoxFromColors(colors)
	queue := []*VBox{vbox}

	// 切分直到达到目标颜色数
	for len(queue) < maxColors {
		// 找到体积最大的vbox
		sort.Slice(queue, func(i, j int) bool {
			return queue[i].volume > queue[j].volume
		})

		largest := queue[0]
		queue = queue[1:]

		left, right := largest.MedianCut()
		if right != nil && len(right.colors) > 0 {
			queue = append(queue, left, right)
		} else {
			queue = append(queue, left)
			break
		}

		if len(queue) >= maxColors {
			break
		}
	}

	// 为每个vbox计算平均颜色
	palette := make([][3]uint8, 0, len(queue))
	for _, box := range queue {
		if len(box.colors) == 0 {
			continue
		}
		var sumR, sumG, sumB uint32
		for _, c := range box.colors {
			sumR += uint32(c[0])
			sumG += uint32(c[1])
			sumB += uint32(c[2])
		}
		count := uint32(len(box.colors))
		palette = append(palette, [3]uint8{
			uint8(sumR / count),
			uint8(sumG / count),
			uint8(sumB / count),
		})
	}

	return palette
}

// PNGCompressor PNG压缩器
type PNGCompressor struct {
	inputPath  string
	outputPath string
}

// NewPNGCompressor 创建新的压缩器
func NewPNGCompressor(inputPath, outputPath string) *PNGCompressor {
	return &PNGCompressor{
		inputPath:  inputPath,
		outputPath: outputPath,
	}
}

// binaryAlpha 透明度二值化
func binaryAlpha(rgba []uint8, threshold uint8) {
	for i := 3; i < len(rgba); i += 4 {
		if rgba[i] >= threshold {
			rgba[i] = 255
		} else {
			rgba[i] = 0
		}
	}
}

// collectOpaqueColors 收集不透明像素的颜色
func collectOpaqueColors(rgba []uint8, width, height int) [][3]uint8 {
	colors := make([][3]uint8, 0)
	for i := 0; i < width*height; i++ {
		offset := i * 4
		alpha := rgba[offset+3]
		if alpha >= 128 { // 不透明或半透明视为不透明
			colors = append(colors, [3]uint8{
				rgba[offset],
				rgba[offset+1],
				rgba[offset+2],
			})
		}
	}
	return colors
}

// findClosestColor 找到最接近的颜色索引
func findClosestColor(r, g, b uint8, palette [][3]uint8) int {
	minDist := int(^uint(0) >> 1)
	bestIndex := 0
	for i, c := range palette {
		dr := int(r) - int(c[0])
		dg := int(g) - int(c[1])
		db := int(b) - int(c[2])
		dist := dr*dr + dg*dg + db*db
		if dist < minDist {
			minDist = dist
			bestIndex = i
		}
	}
	return bestIndex
}

// createIndexedImage 创建索引图像
func createIndexedImage(rgba []uint8, width, height int, palette [][3]uint8) ([]uint8, [][3]uint8) {
	// 调色板：索引0是透明色
	fullPalette := make([][3]uint8, len(palette)+1)
	fullPalette[0] = [3]uint8{0, 0, 0} // 透明色
	for i, c := range palette {
		fullPalette[i+1] = c
	}

	// 创建索引数据
	indices := make([]uint8, width*height)
	for i := 0; i < width*height; i++ {
		offset := i * 4
		alpha := rgba[offset+3]

		if alpha <= 128 {
			// 透明像素使用索引0
			indices[i] = 0
		} else {
			// 不透明像素找到最接近的调色板颜色
			r := rgba[offset]
			g := rgba[offset+1]
			b := rgba[offset+2]
			// +1 因为索引0是透明色
			indices[i] = uint8(findClosestColor(r, g, b, palette) + 1)
		}
	}

	return indices, fullPalette
}

// encodeIndexedPNG 编码索引PNG（最高压缩级别）
func encodeIndexedPNG(width, height int, indices []uint8, palette [][3]uint8, output io.Writer) error {
	// 创建调色板图像
	img := image.NewPaletted(image.Rect(0, 0, width, height), nil)

	// 构建调色板
	pal := make(color.Palette, len(palette))
	for i, c := range palette {
		pal[i] = color.RGBA{c[0], c[1], c[2], 255}
	}
	img.Palette = pal

	// 设置像素数据
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			idx := indices[y*width+x]
			img.SetColorIndex(x, y, idx)
		}
	}

	// 编码PNG，使用最高压缩级别
	encoder := &png.Encoder{
		CompressionLevel: png.BestCompression, // 相当于DEFLATE level 9
		BufferPool:       nil,
	}

	return encoder.Encode(output, img)
}

// Compress 执行压缩
func (c *PNGCompressor) Compress() error {
	// 读取原始PNG文件
	inputFile, err := os.Open(c.inputPath)
	if err != nil {
		return fmt.Errorf("无法打开输入文件: %w", err)
	}
	defer inputFile.Close()

	// 解码PNG
	img, err := png.Decode(inputFile)
	if err != nil {
		return fmt.Errorf("无法解码PNG: %w", err)
	}

	// 获取原始尺寸
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	// 转换为RGBA
	rgba := image.NewRGBA(bounds)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			rgba.Set(x, y, img.At(x, y))
		}
	}

	// 获取原始数据
	rgbaData := rgba.Pix

	// 步骤1: 透明度二值化
	binaryAlpha(rgbaData, 128)

	// 步骤2: 收集不透明像素颜色
	opaqueColors := collectOpaqueColors(rgbaData, width, height)

	var palette [][3]uint8
	if len(opaqueColors) == 0 {
		// 全透明图像
		palette = [][3]uint8{}
	} else {
		// 步骤3: 颜色量化（最多255种颜色，留一个给透明色）
		maxColors := 255
		if len(opaqueColors) < maxColors {
			maxColors = len(opaqueColors)
		}
		palette = Quantize(opaqueColors, maxColors)
	}

	// 步骤4: 创建索引图像
	indices, fullPalette := createIndexedImage(rgbaData, width, height, palette)

	// 步骤5: 编码为PNG（最高压缩级别）
	var outputBuf bytes.Buffer
	if err := encodeIndexedPNG(width, height, indices, fullPalette, &outputBuf); err != nil {
		return fmt.Errorf("编码PNG失败: %w", err)
	}

	// 写入输出文件
	outputFile, err := os.Create(c.outputPath)
	if err != nil {
		return fmt.Errorf("无法创建输出文件: %w", err)
	}
	defer outputFile.Close()

	_, err = outputBuf.WriteTo(outputFile)
	if err != nil {
		return fmt.Errorf("写入输出文件失败: %w", err)
	}

	return nil
}

// GetCompressionRatio 获取压缩比
func (c *PNGCompressor) GetCompressionRatio() (float64, float64, float64, error) {
	inputInfo, err := os.Stat(c.inputPath)
	if err != nil {
		return 0, 0, 0, err
	}

	outputInfo, err := os.Stat(c.outputPath)
	if err != nil {
		return 0, 0, 0, err
	}

	originalSize := float64(inputInfo.Size())
	compressedSize := float64(outputInfo.Size())

	return (1 - compressedSize/originalSize) * 100, originalSize, compressedSize, nil
}

// 批量处理目录
func batchCompress(inputDir, outputDir string) error {
	entries, err := os.ReadDir(inputDir)
	if err != nil {
		return err
	}

	// 确保输出目录存在
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		if len(entry.Name()) < 4 || entry.Name()[len(entry.Name())-4:] != ".png" {
			continue
		}

		inputPath := inputDir + "/" + entry.Name()
		outputPath := outputDir + "/compressed_" + entry.Name()

		fmt.Printf("压缩: %s\n", entry.Name())

		compressor := NewPNGCompressor(inputPath, outputPath)
		if err := compressor.Compress(); err != nil {
			fmt.Printf("  错误: %v\n", err)
			continue
		}

		ratio, _, _, _ := compressor.GetCompressionRatio()
		fmt.Printf("  压缩率: %.2f%%\n", ratio)
	}

	return nil
}

func DoCompress() {
	// 命令行参数
	var (
		inputFile  = flag.String("i", "C:\\Users\\Administrator\\Desktop\\11\\2026-03-25 105030.png", "输入PNG文件路径")
		outputFile = flag.String("o", "compressed.png", "输出PNG文件路径")
		inputDir   = flag.String("dir", "", "批量处理目录（输入目录）")
		outputDir  = flag.String("outdir", "compressed", "批量处理输出目录")
		showHelp   = flag.Bool("h", false, "显示帮助信息")
	)
	flag.Parse()

	if *showHelp {
		fmt.Printf("PNG深度压缩工具 - 调色板优化 + 透明度二值化 + DEFLATE最高压缩\n\n")
		fmt.Printf("使用方法:\n")
		fmt.Printf("  单文件压缩:\n")
		fmt.Printf("    go run png_compress.go -i input.png -o output.png\n\n")
		fmt.Printf("  批量压缩:\n")
		fmt.Printf("    go run png_compress.go -dir ./images -outdir ./compressed\n\n")
		fmt.Printf("参数说明:\n")
		fmt.Printf("  -i      输入PNG文件路径\n")
		fmt.Printf("  -o      输出PNG文件路径（默认: compressed.png）\n")
		fmt.Printf("  -dir    批量处理输入目录\n")
		fmt.Printf("  -outdir 批量处理输出目录（默认: compressed）\n")
		fmt.Printf("  -h      显示帮助信息\n\n")
		fmt.Printf("压缩原理:\n")
		fmt.Printf("  1. 调色板优化: 将24位真彩色转换为8位索引色，颜色数减少到256色以内\n")
		fmt.Printf("  2. 透明度二值化: 将半透明通道转换为完全透明/不透明\n")
		fmt.Printf("  3. 压缩策略优化: 使用DEFLATE最高压缩级别(level 9)配合预测编码\n")
		return
	}

	// 批量压缩模式
	if *inputDir != "" {
		fmt.Printf("开始批量压缩目录: %s\n", *inputDir)
		if err := batchCompress(*inputDir, *outputDir); err != nil {
			fmt.Printf("批量压缩失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("批量压缩完成！")
		return
	}

	// 单文件压缩模式
	if *inputFile == "" {
		fmt.Println("错误: 请指定输入文件 (-i) 或输入目录 (-dir)")
		fmt.Println("使用 -h 查看帮助")
		os.Exit(1)
	}

	fmt.Printf("开始压缩: %s\n", *inputFile)

	compressor := NewPNGCompressor(*inputFile, *outputFile)
	if err := compressor.Compress(); err != nil {
		fmt.Printf("压缩失败: %v\n", err)
		os.Exit(1)
	}

	ratio, originSize, compressedSize, err := compressor.GetCompressionRatio()
	if err != nil {
		fmt.Printf("获取压缩比失败: %v\n", err)
	} else {
		fmt.Printf("压缩成功！\n")
		fmt.Printf("  输出文件: %s\n", *outputFile)
		fmt.Printf("  压缩前: %v B, 压缩后:%v B\n", originSize, compressedSize)
		fmt.Printf("  压缩率: %.2f%%\n", ratio)
	}
}
