package handlers

import (
	"github.com/gin-gonic/gin"
)

// WriteJSON sends a JSON response with the given status code.
func WriteJSON(c *gin.Context, status int, data any) {
	c.JSON(status, data)
}

// WriteError sends a JSON error response.
func WriteError(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": msg})
}
