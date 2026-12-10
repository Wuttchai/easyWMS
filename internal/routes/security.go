package routes

import (
	"context"
	"easywms-demo-v3/internal/handlers"
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Per-instance limiter with bounded memory. Multiple instances need a shared
// gateway limit. Forwarded headers are not trusted by default.
func loginLimit(limit int, window time.Duration) gin.HandlerFunc {
	type entry struct {
		count int
		until time.Time
	}
	var mu sync.Mutex
	entries := map[string]entry{}
	return func(c *gin.Context) {
		now := time.Now()
		mu.Lock()
		for key, value := range entries {
			if !now.Before(value.until) {
				delete(entries, key)
			}
		}
		key := c.ClientIP()
		value, exists := entries[key]
		if !exists && len(entries) >= 10000 {
			mu.Unlock()
			c.Header("Retry-After", "60")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many login attempts; try again later"})
			return
		}
		if !exists {
			value.until = now.Add(window)
		}
		if value.count >= limit {
			retry := int(time.Until(value.until).Seconds()) + 1
			mu.Unlock()
			c.Header("Retry-After", strconv.Itoa(retry))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many login attempts; try again later"})
			return
		}
		value.count++
		entries[key] = value
		mu.Unlock()
		c.Next()
	}
}

func ready(h handlers.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.DB == nil {
			c.JSON(503, gin.H{"status": "unavailable"})
			return
		}
		db, err := h.DB.DB()
		if err != nil {
			c.JSON(503, gin.H{"status": "unavailable"})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if db.PingContext(ctx) != nil {
			c.JSON(503, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(200, gin.H{"status": "ready"})
	}
}
