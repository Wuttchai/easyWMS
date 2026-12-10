package handlers

import (
	"bytes"
	"easywms-demo-v3/internal/models"
	"errors"
	"github.com/boombuler/barcode/code128"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

func barcodePNG(value string) ([]byte, error) {
	if len(value) == 0 || len(value) > 80 {
		return nil, errors.New("barcode must contain 1 to 80 printable ASCII characters")
	}
	for _, c := range value {
		if c < 32 || c > 126 {
			return nil, errors.New("Code 128 label requires printable ASCII; set a barcode using English letters, digits or symbols")
		}
	}
	code, err := code128.Encode(value)
	if err != nil {
		return nil, err
	}
	// Integer scaling and a ten-module quiet zone on both sides preserve scanability.
	const scale, quiet, height = 2, 10, 120
	img := image.NewGray(image.Rect(0, 0, (code.Bounds().Dx()+2*quiet)*scale, height))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	for x := 0; x < code.Bounds().Dx(); x++ {
		r, _, _, _ := code.At(x, 0).RGBA()
		if r == 0 {
			draw.Draw(img, image.Rect((x+quiet)*scale, 10, (x+quiet+1)*scale, height-10), &image.Uniform{C: color.Black}, image.Point{}, draw.Src)
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func (h Handler) ProductBarcode(c *gin.Context) {
	var product models.Product
	if err := h.DB.Where("sku=?", c.Param("sku")).First(&product).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(404, gin.H{"error": "product not found"})
		} else {
			c.JSON(500, gin.H{"error": "unable to load product"})
		}
		return
	}
	value := product.Barcode
	if value == "" {
		value = product.SKU
	}
	png, err := barcodePNG(value)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.Data(200, "image/png", png)
}
