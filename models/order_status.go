package models

const (
	OrderPending          = "PENDING"
	OrderProcessing       = "PROCESSING"
	OrderReadyForDispatch = "READY_FOR_DISPATCH"
	OrderDispatched       = "DISPATCHED"
	OrderCompleted        = "COMPLETED"
	OrderCancelled        = "CANCELLED"
)

// FulfillmentPrevious gives the only previous state for a worker status change.
func FulfillmentPrevious(status string) string {
	switch status {
	case OrderProcessing:
		return OrderPending
	case OrderReadyForDispatch:
		return OrderProcessing
	case OrderDispatched:
		return OrderReadyForDispatch
	case OrderCompleted:
		return OrderDispatched
	default:
		return ""
	}
}
