import 'package:flutter_test/flutter_test.dart';
import 'package:avtoplaneta_app/core/models/part.dart';
import 'package:avtoplaneta_app/features/inventory/providers/inventory_provider.dart';

void main() {
  final parts = <Part>[
    const Part(
      id: 1,
      name: 'Фара левая',
      category: 'Оптика',
      brand: 'Toyota',
      model: 'Camry',
      location: 'Полка A-12',
      address: 'Томск, Профсоюзная 2/11',
      condition: '  Б/У (контракт)  ',
      color: 'Черный металлик',
      transmission: 'АКПП',
      drive: 'Передний',
      supplierCode: 'SUP-10',
      number: '123-AB',
      oemCode: '81150-33630',
      manufacturerCode: 'KOITO-001',
      topBottom: 'Середина',
      photos: ['uploads/1.jpg'],
      quantity: 1,
    ),
    const Part(
      id: 2,
      name: 'Бампер передний',
      category: 'Кузов снаружи',
      brand: 'Honda',
      model: 'Civic',
      location: 'B-2',
      address: 'Новосибирск',
      condition: 'Новый оригинал',
      color: 'Белый',
      transmission: 'АКПП-Вариатор',
      drive: 'Полный',
      supplierCode: 'SUP-100',
      number: '1234',
      oemCode: '81150-99999',
      manufacturerCode: 'DENSO-001',
      topBottom: 'Верх',
      photos: [],
      quantity: 1,
    ),
    const Part(
      id: 3,
      name: 'Буфер капота',
      category: 'Кузов снаружи',
      condition: 'Новое',
      photos: ['uploads/3.jpg'],
      quantity: 1,
    ),
  ];

  group('filterPartsOffline alignment with backend', () {
    test('condition matches Б/У and Новое synonyms without false substring match on БУ', () {
      final bu = filterPartsOffline(
        parts,
        const InventoryFilter(hasPhoto: 'all', condition: ' Б/У '),
      );
      expect(bu.map((p) => p.id), [1]);

      final newer = filterPartsOffline(
        parts,
        const InventoryFilter(hasPhoto: 'all', condition: ' Новое '),
      );
      expect(newer.map((p) => p.id), [2, 3]);
    });

    test('part code filters match normalized form but avoid prefix false positives (123 vs 1234)', () {
      final exactNum = filterPartsOffline(
        parts,
        const InventoryFilter(hasPhoto: 'all', number: ' 123 '),
      );
      expect(exactNum, isEmpty);

      final normNum = filterPartsOffline(
        parts,
        const InventoryFilter(hasPhoto: 'all', number: ' 123ab '),
      );
      expect(normNum.map((p) => p.id), [1]);

      final normOem = filterPartsOffline(
        parts,
        const InventoryFilter(hasPhoto: 'all', oemCode: '8115033630'),
      );
      expect(normOem.map((p) => p.id), [1]);
    });

    test('discrete fields match strictly (АКПП != АКПП-Вариатор, SUP-10 != SUP-100)', () {
      final trans = filterPartsOffline(
        parts,
        const InventoryFilter(hasPhoto: 'all', transmission: ' акпп '),
      );
      expect(trans.map((p) => p.id), [1]);

      final sup = filterPartsOffline(
        parts,
        const InventoryFilter(hasPhoto: 'all', supplierCode: ' sup-10 '),
      );
      expect(sup.map((p) => p.id), [1]);
    });

    test('flexible fields match substrings and trim spaces, topBottom matches Середина/center', () {
      final res = filterPartsOffline(
        parts,
        const InventoryFilter(
          hasPhoto: 'with',
          color: ' черный ',
          location: ' A-12 ',
          address: ' профсоюзная ',
          topBottom: ' center ',
        ),
      );
      expect(res.map((p) => p.id), [1]);
    });
  });
}
