import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:avtoplaneta_app/core/models/part.dart';
import 'package:avtoplaneta_app/core/utils/drom_search.dart';
import 'package:avtoplaneta_app/features/inventory/widgets/part_context_sheet.dart';

void main() {
  group('buildBazaDromSearchUrl', () {
    test('returns base url for empty or whitespace query', () {
      expect(
        buildBazaDromSearchUrl(''),
        'https://baza.drom.ru/sell_spare_parts/',
      );
      expect(
        buildBazaDromSearchUrl('   '),
        'https://baza.drom.ru/sell_spare_parts/',
      );
    });

    test('normalizes spaces and encodes query parameter', () {
      expect(
        buildBazaDromSearchUrl('  Фара   Toyota   Corolla  '),
        'https://baza.drom.ru/sell_spare_parts/?query=%D0%A4%D0%B0%D1%80%D0%B0+Toyota+Corolla',
      );
    });
  });

  group('buildBazaDromPartQuery', () {
    test('combines name, brand, model, and bodyBrand', () {
      const part = Part(
        name: 'Фара правая',
        brand: 'Toyota',
        model: 'Camry',
        bodyBrand: 'ACV40',
        engineBrand: '2AZ-FE',
      );
      expect(buildBazaDromPartQuery(part), 'Фара правая Toyota Camry ACV40');
    });

    test('does not duplicate tokens already present in part name', () {
      const part = Part(
        name: 'Бампер передний Toyota Camry V40',
        brand: 'toyota',
        model: 'Camry',
        bodyBrand: 'ACV40',
      );
      expect(
        buildBazaDromPartQuery(part),
        'Бампер передний Toyota Camry V40 ACV40',
      );
    });

    test('falls back to engineBrand when bodyBrand is empty', () {
      const part = Part(
        name: 'Генератор',
        brand: 'Honda',
        model: 'Accord',
        bodyBrand: '  ',
        engineBrand: 'K24A',
      );
      expect(buildBazaDromPartQuery(part), 'Генератор Honda Accord K24A');
    });

    test('falls back to tireModel when brand and model are empty', () {
      const part = Part(
        name: 'Шина летняя',
        tireModel: 'Pilot Sport 5',
      );
      expect(buildBazaDromPartQuery(part), 'Шина летняя Pilot Sport 5');
    });
  });

  group('normalizeDromPropertyQuery', () {
    test('normalizes front_rear values', () {
      expect(normalizeDromPropertyQuery('front_rear', 'F (Перед)'), 'перед');
      expect(normalizeDromPropertyQuery('front_rear', 'R (Зад)'), 'зад');
      expect(normalizeDromPropertyQuery('front_rear', 'f'), 'перед');
      expect(normalizeDromPropertyQuery('front_rear', 'Передний'), 'перед');
    });

    test('normalizes left_right values', () {
      expect(normalizeDromPropertyQuery('left_right', 'L (Лево)'), 'лево');
      expect(normalizeDromPropertyQuery('left_right', 'R (Право)'), 'право');
      expect(normalizeDromPropertyQuery('left_right', 'r'), 'право');
      expect(normalizeDromPropertyQuery('left_right', 'Левый'), 'лево');
    });

    test('returns trimmed original value for other properties', () {
      expect(
        normalizeDromPropertyQuery('oem_code', ' 81110-33770 '),
        '81110-33770',
      );
    });
  });

  group('formatPartInfoForClipboard', () {
    test('formats populated part fields cleanly', () {
      const part = Part(
        name: 'Крыло левое',
        price: 4500,
        quantity: 2,
        category: 'Кузов',
        brand: 'Nissan',
        model: 'X-Trail',
        bodyBrand: 'T31',
        oemCode: 'F3101-JG0MA',
        location: 'A-12',
      );
      final text = formatPartInfoForClipboard(part);
      expect(text, contains('Крыло левое'));
      expect(text, contains('Цена: 4500 ₽'));
      expect(text, contains('В наличии: 2 шт.'));
      expect(text, contains('OEM: F3101-JG0MA'));
      expect(text, contains('Склад: A-12'));
    });
  });

  group('showPartContextSheet widget', () {
    testWidgets('shows property copy, Drom search, and part actions', (
      WidgetTester tester,
    ) async {
      const part = Part(
        id: 1,
        name: 'Фара левая',
        brand: 'Toyota',
        model: 'Camry',
        bodyBrand: 'XV70',
        oemCode: '81150-33D30',
        frontRear: 'F',
      );

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: Builder(
              builder: (context) => ElevatedButton(
                onPressed: () => showPartContextSheet(
                  context,
                  part: part,
                  target: PartPropertyTarget(
                    label: 'Перед / зад',
                    value: 'F (Перед)',
                    code: 'front_rear',
                  ),
                  onSelectPart: () {},
                ),
                child: const Text('Open'),
              ),
            ),
          ),
        ),
      );

      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();

      expect(find.text('Перед / зад'), findsOneWidget);
      expect(find.text('Копировать «F (Перед)»'), findsOneWidget);
      expect(find.text('Искать «перед» в Базе Дром'), findsOneWidget);
      expect(find.text('Найти запчасть в Базе Дром'), findsOneWidget);
      expect(find.text('Искать по OEM (81150-33D30) в Базе Дром'), findsOneWidget);
      expect(find.text('Копировать информацию о запчасти'), findsOneWidget);
      expect(find.text('Выбрать запчасть'), findsOneWidget);
    });
  });
}
