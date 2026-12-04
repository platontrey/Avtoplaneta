/// Централизованные эндпоинты бэкенд API для предотвращения опечаток и рассинхронизации маршрутов.
abstract class ApiEndpoints {
  // Orders
  static const String orders = '/api/v1/orders';
  static const String completedOrders = '/api/v1/orders?state=completed';
  static String orderById(int id) => '/api/v1/orders/$id';
  static String completeOrder(int id) => '/api/v1/orders/$id/complete';
  static String orderItems(int orderId) => '/api/v1/orders/$orderId/items';
  static String orderItem(int orderId, int itemId) =>
      '/api/v1/orders/$orderId/items/$itemId';

  // Customers
  static const String customers = '/api/v1/orders/customers';
  static String customerById(int id) => '/api/v1/orders/customers/$id';

  // Inventory & Parts
  static const String parts = '/api/v1/parts';
  static String partById(int id) => '/api/v1/parts/$id';
  static String partItem(int id) => '/api/v1/parts/item/$id';
  static String duplicatePart(int id) => '/api/v1/parts/$id/duplicate';
  static const String partCatalog = '/api/part-catalog';
  static const String vehicleCatalog = '/api/vehicle-catalog';
  static const String defectReports = '/api/defect-reports';
  static String uploadPartPhoto(int partId) => '/api/uploadpartphoto/$partId';
  static const String shelves = '/api/v1/shelves';
  static const String adminShelves = '/api/v1/admin/shelves';
  static String adminShelfById(int id) => '/api/v1/admin/shelves/$id';

  // Statistics
  static const String statistics = '/api/v1/statistics';

  // Auth
  static const String authMe = '/auth/me';
  static const String authLogin = '/auth/login';
  static const String authLogout = '/auth/logout';
  static const String authRefresh = '/auth/refresh';

  // Admin
  static const String adminUsers = '/api/v1/admin/users';
  static String adminUserById(int id) => '/api/v1/admin/users/$id';
  static const String adminSupplierCodes = '/api/v1/admin/supplier-codes';
  static const String adminStatus = '/api/v1/admin/status';
  static const String adminLogs = '/api/v1/admin/logs';
  static const String adminUserActivityLogs = '/api/v1/admin/user-activity-logs';

  // Messaging
  static const String conversations = '/api/messaging/conversations';
  static const String messagingUsers = '/api/messaging/users';
  static const String dromDialogs = '/api/messaging/drom/dialogs';
  static const String dromMessages = '/api/messaging/drom/messages';
  static const String dromAuthStatus = '/api/messaging/drom/auth/status';
  static const String dromAuthLogin = '/api/messaging/drom/auth/login';
  static const String dromAuthSession = '/api/messaging/drom/auth/session';
  static const String dromAuthLogout = '/api/messaging/drom/auth/logout';
}
