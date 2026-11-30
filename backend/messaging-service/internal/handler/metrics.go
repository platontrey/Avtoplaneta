package handler

import (
	"github.com/prometheus/client_golang/prometheus"
)

var (
	dbErrorsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "avtoplaneta_db_errors_total",
			Help: "Total number of database errors",
		},
		[]string{"operation", "service"},
	)
	businessOperationsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "avtoplaneta_business_operations_total",
			Help: "Total number of business operations",
		},
		[]string{"operation", "service", "status"},
	)
)

func init() {
	_ = prometheus.Register(dbErrorsTotal)
	_ = prometheus.Register(businessOperationsTotal)
}

// RecordDBError инкрементирует счетчик ошибок БД
func RecordDBError(operation, service string) {
	dbErrorsTotal.WithLabelValues(operation, service).Inc()
}

// RecordBusinessOperation инкрементирует счетчик бизнес-операций
func RecordBusinessOperation(operation, service, status string) {
	businessOperationsTotal.WithLabelValues(operation, service, status).Inc()
}
