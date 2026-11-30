package handler

import (
	"strings"

	"github.com/gin-gonic/gin"

	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/ginmw"
	"avtoplaneta/pkg/metrics"
)

// SetupRoutes настраивает маршруты для приложения с dependency injection
func SetupRoutes(r *gin.Engine, handler *Handler) {
	// Регистрация health-проверок (/health, /health/live, /health/ready, /live, /ready)
	handler.HealthChecker().RegisterRoutes(r)

	// Add metrics middleware via shared pkg/metrics (с защитой от Cardinality Explosion через c.FullPath())
	r.Use(metrics.GinMiddleware("parts-service"))

	// Add /metrics endpoint
	r.GET("/metrics", metrics.Handler())

	// ─── Публичные read-only маршруты витрины и каталогов ───────────────────────
	for _, path := range []string{"/api/v1/inventory", "/api/inventory"} {
		r.GET(path, handler.GetInventoryHandler)
	}
	for _, path := range []string{"/api/v1/parts/item/:id", "/api/v1/parts/:id", "/api/inventory/:id"} {
		r.GET(path, handler.GetPartByIDHandler)
	}
	for _, path := range []string{"/api/v1/statistics", "/api/statistics"} {
		r.GET(path, handler.GetStatisticsHandler)
	}
	for _, path := range []string{"/api/v1/part-catalog", "/api/v1/catalogs/parts", "/api/part-catalog"} {
		r.GET(path, handler.GetPartCatalogHandler)
	}
	for _, path := range []string{"/api/v1/vehicle-catalog", "/api/v1/catalogs/vehicles", "/api/vehicle-catalog"} {
		r.GET(path, handler.GetVehicleCatalogHandler)
	}
	for _, path := range []string{"/api/v1/shelves", "/api/shelves"} {
		r.GET(path, handler.GetShelvesHandler)
	}

	// ─── Защищенные маршруты модификации склада (operator, manager, admin) ─────
	authStaff := r.Group("")
	authStaff.Use(ginmw.RequireAuth(), ginmw.RequireRole(constants.RoleAdmin, constants.RoleManager, constants.RoleOperator))
	{
		for _, path := range []string{"/api/v1/parts", "/api/addpart"} {
			authStaff.POST(path, handler.AddPartHandler)
		}
		for _, path := range []string{"/api/v1/parts/:id", "/api/updatepart/:id"} {
			authStaff.PUT(path, handler.UpdatePartHandler)
		}
		for _, path := range []string{"/api/v1/parts/:id", "/api/deletepart/:id"} {
			authStaff.DELETE(path, handler.DeletePartHandler)
		}
		for _, path := range []string{"/api/v1/parts/:id/mark-deletion", "/api/markpartfordeletion/:id"} {
			authStaff.POST(path, handler.MarkPartForDeletionHandler)
		}
		for _, path := range []string{"/api/v1/parts/:id/duplicate", "/api/parts/:id/duplicate"} {
			authStaff.POST(path, handler.DuplicatePartHandler)
		}
		for _, path := range []string{"/api/v1/uploadpartphoto/:id", "/api/v1/parts/:id/photos", "/api/uploadpartphoto/:id"} {
			authStaff.POST(path, handler.UploadPartPhotoHandler)
		}
		for _, path := range []string{"/api/v1/deletepartphoto/:id", "/api/v1/parts/:id/photo", "/api/deletepartphoto/:id"} {
			authStaff.DELETE(path, handler.DeletePartPhotoHandler)
		}
		for _, path := range []string{"/api/v1/defect-reports/preview", "/api/defect-reports/preview"} {
			authStaff.POST(path, handler.PreviewDefectReportHandler)
		}
		for _, path := range []string{"/api/v1/defect-reports", "/api/defect-reports"} {
			authStaff.POST(path, handler.CreateDefectReportHandler)
		}
	}

	// ─── Административные маршруты (только admin) ──────────────────────────────
	authAdmin := r.Group("")
	authAdmin.Use(ginmw.RequireAuth(), ginmw.RequireRole(constants.RoleAdmin))
	{
		for _, path := range []string{"/api/v1/statistics/earnings", "/api/statistics/update-earnings"} {
			authAdmin.POST(path, handler.UpdateEarningsHandler)
		}
		for _, path := range []string{"/api/v1/admin/parts/bulk-delete", "/api/admin/bulk-delete-parts"} {
			authAdmin.DELETE(path, handler.BulkDeletePartsHandler)
			authAdmin.POST(path, handler.BulkDeletePartsHandler)
		}
		for _, path := range []string{"/api/v1/admin/parts/bulk-update", "/api/admin/bulk-update-parts"} {
			authAdmin.PUT(path, handler.BulkUpdatePartsHandler)
			authAdmin.POST(path, handler.BulkUpdatePartsHandler)
		}
		for _, path := range []string{"/api/v1/admin/supplier-codes", "/api/admin/supplier-codes"} {
			authAdmin.GET(path, handler.GetSupplierCodesHandler)
		}
		for _, path := range []string{"/api/v1/admin/parts/zero-quantity", "/api/admin/delete-zero-quantity-parts/:supplier_code"} {
			authAdmin.DELETE(path, handler.DeleteZeroQuantityPartsBySupplierHandler)
			authAdmin.POST(path, handler.DeleteZeroQuantityPartsBySupplierHandler)
		}
		for _, path := range []string{"/api/v1/admin/shelves", "/api/admin/shelves"} {
			authAdmin.POST(path, handler.CreateShelfHandler)
		}
		for _, path := range []string{"/api/v1/admin/shelves/:id", "/api/admin/shelves/:id"} {
			authAdmin.DELETE(path, handler.DeleteShelfHandler)
		}
	}

	// Статическое обслуживание файлов для загрузок
	uploads := r.Group("/uploads", uploadsCacheControl())
	uploads.Static("", "./uploads")
}

// CORSMiddleware делегирует настройку CORS в единый пакет ginmw.CORS
func CORSMiddleware() gin.HandlerFunc {
	return ginmw.CORS()
}

// uploadsCacheControl проставляет политику кэширования для файлов из /uploads.
func uploadsCacheControl() gin.HandlerFunc {
	return func(c *gin.Context) {
		if strings.HasSuffix(c.Request.URL.Path, "pricelist.xml") {
			c.Header("Cache-Control", "no-cache")
		} else {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		}
		c.Next()
	}
}
