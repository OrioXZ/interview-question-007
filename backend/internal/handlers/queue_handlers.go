package handlers

import (
	"errors"
	"net/http"
	"sync"
	"time"

	appdb "it-approval-backend/internal/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var queueMu sync.Mutex
var errQueueFull = errors.New("queue reached Z9")
var errInvalidQueueNumber = errors.New("invalid current queue number")

func RegisterQueueRoutes(r *gin.Engine, db *gorm.DB) {
	h := &Handlers{DB: db}

	r.GET("/queue/current", h.GetCurrentQueue)
	r.POST("/queue/next", h.NextQueue)
	r.POST("/queue/clear", h.ClearQueue)
}

func (h *Handlers) GetCurrentQueue(c *gin.Context) {
	// Reading can recreate an uninitialized state row.
	queueMu.Lock()
	defer queueMu.Unlock()

	state, err := getQueueState(h.DB.WithContext(c.Request.Context()))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	response := gin.H{"queue_number": state.CurrentNumber}
	if state.CurrentNumber != "" && state.CurrentNumber != "00" {
		issuedAt, err := time.Parse(time.DateTime, state.UpdatedAt)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "invalid queue issue time"})
			return
		}
		response["issued_at"] = issuedAt
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, response)
}

func (h *Handlers) NextQueue(c *gin.Context) {
	queueMu.Lock()
	defer queueMu.Unlock()

	var next string
	var issuedAt time.Time
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		state, err := getQueueState(tx)
		if err != nil {
			return err
		}
		next, err = nextQueueNumber(state.CurrentNumber)
		if err != nil {
			return err
		}
		if err := tx.Model(&state).Update("current_number", next).Error; err != nil {
			return err
		}
		// SQLite writes updated_at in the queue_state update trigger.
		if err := tx.Select("updated_at").First(&state).Error; err != nil {
			return err
		}
		issuedAt, err = time.Parse(time.DateTime, state.UpdatedAt)
		return err
	})
	if errors.Is(err, errQueueFull) || errors.Is(err, errInvalidQueueNumber) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"queue_number": next, "issued_at": issuedAt})
}

func (h *Handlers) ClearQueue(c *gin.Context) {
	queueMu.Lock()
	defer queueMu.Unlock()

	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		state, err := getQueueState(tx)
		if err != nil {
			return err
		}
		return tx.Model(&state).Update("current_number", "00").Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"queue_number": "00"})
}

func getQueueState(tx *gorm.DB) (appdb.QueueState, error) {
	var state appdb.QueueState
	err := tx.First(&state, "id = ?", 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		state = appdb.QueueState{ID: 1, CurrentNumber: "00"}
		err = tx.Create(&state).Error
	}
	return state, err
}

func nextQueueNumber(current string) (string, error) {
	if current == "" || current == "00" {
		return "A0", nil
	}
	if len(current) != 2 || current[0] < 'A' || current[0] > 'Z' || current[1] < '0' || current[1] > '9' {
		return "", errInvalidQueueNumber
	}
	if current == "Z9" {
		return "", errQueueFull
	}
	if current[1] < '9' {
		return string([]byte{current[0], current[1] + 1}), nil
	}
	return string([]byte{current[0] + 1, '0'}), nil
}
