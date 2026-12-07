
package models

import "time"

type PackageSize struct {
    ID          string    `json:"id" db:"id"`
    Name        string    `json:"name" db:"name"`
    WeightGrams int       `json:"weight_grams" db:"weight_grams"`
    IsActive    bool      `json:"is_active" db:"is_active"`
    CreatedAt   time.Time `json:"created_at" db:"created_at"`
}
