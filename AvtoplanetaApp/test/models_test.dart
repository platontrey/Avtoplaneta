import 'package:flutter_test/flutter_test.dart';
import 'package:avtoplaneta_app/core/models/part.dart';
import 'package:avtoplaneta_app/core/models/order.dart';
import 'package:avtoplaneta_app/core/models/statistics.dart';
import 'package:avtoplaneta_app/core/models/user.dart';
import 'package:avtoplaneta_app/features/inventory/data/part_catalog.dart';
import 'package:avtoplaneta_app/features/inventory/data/vehicle_catalog.dart';
import 'package:avtoplaneta_app/features/inventory/providers/inventory_provider.dart';

void main() {
  group('Part Model Tests', () {
    test('parsing from json', () {
      final partJson = {
        'id': 12,
        'name': 'Фара левая',
        'description': 'Б/У, оригинал',
        'category': 'Оптика',
        'price': 15000.50,
        'quantity': 3,
        'brand': 'Toyota',
        'model': 'Camry',
        'color': 'Черный',
        'condition': 'Хорошее',
        'oem_code': '81150-33630',
        'supplier_code': 'SUPP-998',
        'vin': 'WBAXX...1',
        'car_release_period': '2001-2007',
        'location': 'Стеллаж A-1',
        'salesman': 'Иван',
        'photos': ['/uploads/photo1.jpg', '/uploads/photo2.jpg'],
        'created_at': '2026-06-12T15:23:40Z',
        'marked_for_deletion': false,
      };

      final part = Part.fromJson(partJson);
      expect(part.id, 12);
      expect(part.name, 'Фара левая');
      expect(part.price, 15000.50);
      expect(part.quantity, 3);
      expect(part.carReleasePeriod, '2001-2007');
      expect(part.photos.length, 2);
      expect(part.photos[0], '/uploads/photo1.jpg');
      expect(part.createdAt, isNotNull);
      expect(part.markedForDeletion, false);
    });

    test('serialization to json', () {
      final partToSerialize = Part(
        id: 99,
        name: 'Стартер',
        category: 'Двигатель',
        price: 5000.00,
        quantity: 1,
        brand: 'BMW',
        model: 'E90',
        carReleasePeriod: '2005-2011',
        location: 'Полка 2',
      );

      final serialized = partToSerialize.toJson();
      expect(serialized['name'], 'Стартер');
      expect(serialized['category'], 'Двигатель');
      expect(serialized['price'], 5000.0);
      expect(serialized['quantity'], 1);
      expect(serialized['brand'], 'BMW');
      expect(serialized['car_release_period'], '2005-2011');
      expect(serialized['location'], 'Полка 2');
    });

    test('supports the current API photo and camelCase fields', () {
      final part = Part.fromJson({
        'id': 7,
        'name': 'Бампер',
        'quantity': 1,
        'photo': '/uploads/bumper.jpg',
        'oemCode': 'OEM-7',
        'supplierCode': 'SUP-7',
      });

      expect(part.photos, ['/uploads/bumper.jpg']);
      expect(part.oemCode, 'OEM-7');
      expect(part.supplierCode, 'SUP-7');
    });

    test('supports category and zero price for editing part', () {
      final part = Part.fromJson({
        'id': 8,
        'name': 'Капот',
        'category': 'Кузовные запчасти',
        'price': 0,
        'quantity': 1,
      });

      expect(part.category, 'Кузовные запчасти');
      expect(part.price, 0.0);
    });

    test('availability respects the API status with quantity fallback', () {
      final unavailable = Part.fromJson({
        'id': 8,
        'name': 'Деталь',
        'quantity': 5,
        'status': false,
      });
      final legacyAvailable = Part.fromJson({
        'id': 9,
        'name': 'Другая деталь',
        'quantity': 2,
      });

      expect(unavailable.isAvailable, false);
      expect(legacyAvailable.isAvailable, true);
    });
  });

  group('Inventory Filter Tests', () {
    test('counts every non-default advanced filter', () {
      const filter = InventoryFilter(
        category: 'Трансмиссия',
        brand: 'BMW',
        model: 'E90',
        location: 'A-12',
        salesman: 'Иван',
        status: 'true',
        hasPhoto: 'without',
      );

      expect(filter.activeFilterCount, 7);
    });

    test('copyWith can clear a filter and reset cursor', () {
      const filter = InventoryFilter(brand: 'BMW', cursor: 'cur-123');
      final cleared = filter.copyWith(brand: '', cursor: '');

      expect(cleared.brand, isEmpty);
      expect(cleared.cursor, isEmpty);
      expect(cleared.activeFilterCount, 0);
    });

    test('defaults to hasPhoto with', () {
      const filter = InventoryFilter();
      expect(filter.hasPhoto, 'with');
      expect(filter.toQueryParameters()['hasPhoto'], 'with');
      expect(filter.toQueryParameters().containsKey('cursor'), false);
      expect(filter.activeFilterCount, 0);
    });

    test('builds the exact query supported by the inventory API', () {
      const filter = InventoryFilter(
        search: 'рейка',
        category: 'Рулевое управление',
        brand: 'BMW',
        model: 'E90',
        location: 'A-12',
        salesman: 'Иван',
        status: 'true',
        hasPhoto: 'with',
        cursor: 'cur-xyz',
      );

      expect(filter.toQueryParameters(), {
        'cursor': 'cur-xyz',
        'limit': 20,
        'search': 'рейка',
        'category': 'Рулевое управление',
        'brand': 'BMW',
        'model': 'E90',
        'location': 'A-12',
        'salesman': 'Иван',
        'status': 'true',
        'hasPhoto': 'with',
      });
    });

    test('InventoryResponse parses cursor pagination metadata', () {
      final res = InventoryResponse.fromJson({
        'parts': const [],
        'total': 42,
        'limit': 20,
        'next_cursor': 'next-abc',
        'has_more': true,
      });

      expect(res.total, 42);
      expect(res.limit, 20);
      expect(res.nextCursor, 'next-abc');
      expect(res.hasMore, true);
    });
  });

  group('API parity model tests', () {
    test('statistics accepts the camelCase response used by the website', () {
      final statistics = StatisticsData.fromJson({
        'totalParts': 4,
        'totalQuantity': 9,
        'totalValue': 125000.5,
        'totalEarnings': 25000,
        'categories': [
          {'name': 'Оптика', 'count': 3},
        ],
        'monthlySales': [
          {'month': '2026-08', 'sales': 25000},
        ],
      });

      expect(statistics.totalParts, 4);
      expect(statistics.totalQuantity, 9);
      expect(statistics.totalValue, 125000.5);
      expect(statistics.totalEarnings, 25000);
      expect(statistics.categories.single.name, 'Оптика');
      expect(statistics.monthlySales.single.month, '2026-08');
    });

    test('statistics keeps compatibility with snake_case responses', () {
      final statistics = StatisticsData.fromJson({
        'total_parts': '2',
        'total_quantity': 5,
        'total_value': '1000.25',
        'total_earnings': 300,
        'monthly_sales': const [],
      });

      expect(statistics.totalParts, 2);
      expect(statistics.totalValue, 1000.25);
    });

    test('statistics calculates growth and falls back to earnings growth when zero', () {
      final statsWithFallback = StatisticsData.fromJson({
        'total_parts': 100,
        'total_quantity': 200,
        'total_value': 500000.0,
        'total_earnings': 150000.0,
        'parts_growth': 0.0,
        'quantity_growth': 0.0,
        'value_growth': 0.0,
        'earnings_growth': 15.5,
      });

      expect(statsWithFallback.earningsGrowth, 15.5);
      expect(statsWithFallback.effectiveEarningsGrowth, 15.5);
      expect(statsWithFallback.effectivePartsGrowth, 15.5);
      expect(statsWithFallback.effectiveQuantityGrowth, 15.5);
      expect(statsWithFallback.effectiveValueGrowth, 15.5);

      final statsWithMonthly = StatisticsData.fromJson({
        'total_parts': 100,
        'total_quantity': 200,
        'total_value': 500000.0,
        'total_earnings': 150000.0,
        'monthly_sales': [
          {'month': '2026-08', 'sales': 100000.0},
          {'month': '2026-09', 'sales': 120000.0},
        ],
      });

      expect(statsWithMonthly.effectiveEarningsGrowth, 20.0);
      expect(statsWithMonthly.effectivePartsGrowth, 20.0);
      expect(statsWithMonthly.effectiveQuantityGrowth, 20.0);
      expect(statsWithMonthly.effectiveValueGrowth, 20.0);

      final statsWithIndividual = StatisticsData.fromJson({
        'total_parts': 100,
        'total_quantity': 200,
        'total_value': 500000.0,
        'total_earnings': 150000.0,
        'parts_growth': 5.2,
        'quantity_growth': -3.1,
        'value_growth': 8.0,
        'earnings_growth': 15.5,
      });

      expect(statsWithIndividual.effectivePartsGrowth, 5.2);
      expect(statsWithIndividual.effectiveQuantityGrowth, -3.1);
      expect(statsWithIndividual.effectiveValueGrowth, 8.0);
      expect(statsWithIndividual.effectiveEarningsGrowth, 15.5);
    });

    test('orders use the same field names as the website', () {
      final order = Order.fromJson({
        'id': 11,
        'part': 'Фара левая',
        'seller': 'Иван',
        'part_id': 12,
        'status': 'red',
        'status_text': '',
      });

      expect(order.partName, 'Фара левая');
      expect(order.sellerName, 'Иван');
      expect(order.displayStatusText, 'Нужен транспорт');
    });

    test('orders parse item quantities and format dates client-side', () {
      final order = Order.fromJson({
        'id': 21,
        'part': 'Комплект подвески',
        'status': 'yellow',
        'status_text': 'Needs delivery',
        'created_at': '2026-08-06T12:30:00Z',
        'completed_at': '2026-08-07T15:45:00Z',
        'items': [
          {'id': 1, 'part_id': 10, 'quantity': 2, 'price': 5000},
          {'id': 2, 'part_id': 11, 'quantity': 3, 'price': 2500.5},
        ],
      });

      expect(order.totalQuantity, 5);
      expect(order.createdAtFormatted, matches(r'^\d{2}\.\d{2}\.\d{4} \d{2}:\d{2}$'));
      expect(order.completedAtFormatted, matches(r'^\d{2}\.\d{2}\.\d{4} \d{2}:\d{2}$'));
      expect(
        order.formatTimeAgo(now: DateTime.utc(2026, 8, 6, 12, 45)),
        '15 мин. назад',
      );
      expect(
        order.formatTimeAgo(now: DateTime.utc(2026, 8, 8, 12, 30)),
        '2 дня назад',
      );
      expect(order.items.last.price, 2500.5);
      expect(order.displayStatusText, 'Нужна доставка');
    });
  });

  group('User Model Tests', () {
    test('admin role checks', () {
      final admin = User.fromJson({
        'id': 1,
        'email': 'admin@avtoplaneta.ru',
        'name': 'Администратор',
        'role': 'admin',
      });
      expect(admin.isAdmin, true);
      expect(admin.isManager, true);
      expect(admin.isOperator, true);
    });

    test('manager role checks', () {
      final manager = User.fromJson({
        'id': 2,
        'email': 'manager@avtoplaneta.ru',
        'name': 'Менеджер',
        'role': 'manager',
      });
      expect(manager.isAdmin, false);
      expect(manager.isManager, true);
      expect(manager.isOperator, true);
    });

    test('operator role checks', () {
      final operatorUser = User.fromJson({
        'id': 3,
        'email': 'operator@avtoplaneta.ru',
        'name': 'Оператор',
        'role': 'operator',
      });
      expect(operatorUser.isAdmin, false);
      expect(operatorUser.isManager, false);
      expect(operatorUser.isOperator, true);
    });
  });

  group('Part catalog metadata', () {
    test('parses attributes used by client forms', () {
      final catalog = PartCatalog.fromJson({
        'version': 'test',
        'attributes': [
          {
            'code': 'transmission',
            'label': 'Тип трансмиссии',
            'input_type': 'select',
            'options': ['АКПП', 'МКПП'],
          },
        ],
        'part_form_categories': const [],
      });

      expect(catalog.version, 'test');
      expect(catalog.optionsForAttribute('transmission'), ['АКПП', 'МКПП']);
    });
  });

  group('InventoryFilter and Categories', () {
    test('InventoryFilter activeFilterCount with category', () {
      const filter = InventoryFilter(
        category: 'Тормозная система',
        brand: 'Toyota',
      );
      expect(filter.activeFilterCount, 2);
    });

    test('InventoryFilter toQueryParameters includes search and category', () {
      const filter = InventoryFilter(
        search: 'АКПП ACV30',
        category: 'Трансмиссия',
        brand: 'Toyota',
      );
      final params = filter.toQueryParameters();
      expect(params['search'], 'АКПП ACV30');
      expect(params['category'], 'Трансмиссия');
      expect(params['brand'], 'Toyota');
    });

    test('InventoryFilter preserves multi-search query string in query parameters', () {
      const filter = InventoryFilter(
        search: 'бампер, фара или капот; крыло',
      );
      final params = filter.toQueryParameters();
      expect(params['search'], 'бампер, фара или капот; крыло');
    });
  });

  group('VehicleCatalog tests', () {
    final catalog = VehicleCatalog.fromJson({
      'version': 'test-1',
      'brands': [
        {
          'name': 'Toyota',
          'bodies': ['ACV40', 'NZE121'],
          'engines': ['1NZ-FE', '2AZ-FE'],
          'models': [
            {
              'name': 'Corolla',
              'bodies': ['NZE121'],
              'engines': ['1NZ-FE'],
            },
            {
              'name': 'EmptyModel',
            },
          ],
        },
      ],
    });

    test('modelsOf returns models for brand case-insensitively', () {
      expect(catalog.modelsOf('Toyota'), ['Corolla', 'EmptyModel']);
      expect(catalog.modelsOf('toyota'), ['Corolla', 'EmptyModel']);
      expect(catalog.modelsOf('Audi'), isEmpty);
    });

    test('bodiesOf returns model bodies or falls back to brand bodies', () {
      expect(catalog.bodiesOf('toyota', 'corolla'), ['NZE121']);
      expect(catalog.bodiesOf('toyota', 'EmptyModel'), ['ACV40', 'NZE121']);
      expect(catalog.bodiesOf('toyota'), ['ACV40', 'NZE121']);
      expect(catalog.bodiesOf('Audi'), isEmpty);
    });

    test('enginesOf returns model engines or falls back to brand engines', () {
      expect(catalog.enginesOf('toyota', 'corolla'), ['1NZ-FE']);
      expect(catalog.enginesOf('toyota', 'EmptyModel'), ['1NZ-FE', '2AZ-FE']);
      expect(catalog.enginesOf('toyota'), ['1NZ-FE', '2AZ-FE']);
      expect(catalog.enginesOf('Audi'), isEmpty);
    });
  });
}
