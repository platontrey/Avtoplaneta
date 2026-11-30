/*
 * Copyright (c) 2026 Avtoplaneta. All rights reserved.
 */

import 'package:flutter/material.dart';
import 'package:url_launcher/url_launcher.dart';
import '../models/part.dart';

const String _bazaDromBaseUrl = 'https://baza.drom.ru/sell_spare_parts/';

bool _containsToken(String haystack, String needle) {
  if (haystack.isEmpty || needle.isEmpty) return false;
  final escaped = RegExp.escape(needle);
  final pattern = RegExp(
    '(^|[\\s,./;()\\-])$escaped(\$|[\\s,./;()\\-])',
    caseSensitive: false,
  );
  return pattern.hasMatch(haystack);
}

/// Формирует прямую ссылку поиска запчастей на baza.drom.ru.
Uri buildBazaDromSearchUri(String query) {
  final normalized = query.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (normalized.isEmpty) {
    return Uri.parse(_bazaDromBaseUrl);
  }
  return Uri.https('baza.drom.ru', '/sell_spare_parts/', {'query': normalized});
}

String buildBazaDromSearchUrl(String query) =>
    buildBazaDromSearchUri(query).toString();

/// Формирует поисковый запрос для запчасти целиком (название, марка, модель, кузов/двигатель)
/// без дублирования уже присутствующих в названии токенов.
String buildBazaDromPartQuery(Part part) {
  final candidates = <String?>[
    part.name,
    part.brand,
    part.model,
    part.bodyBrand,
  ];

  if ((part.bodyBrand?.trim().isEmpty ?? true) &&
      (part.engineBrand?.trim().isNotEmpty ?? false)) {
    candidates.add(part.engineBrand);
  }

  if ((part.brand?.trim().isEmpty ?? true) &&
      (part.model?.trim().isEmpty ?? true) &&
      (part.tireModel?.trim().isNotEmpty ?? false)) {
    candidates.add(part.tireModel);
  }

  var result = '';
  for (final raw in candidates) {
    final token = raw?.trim().replaceAll(RegExp(r'\s+'), ' ') ?? '';
    if (token.isEmpty) continue;
    if (result.isEmpty) {
      result = token;
    } else if (!_containsToken(result, token)) {
      result = '$result $token';
    }
  }

  return result;
}

/// Нормализует значение свойства для более точного поиска на Базе Дром.
String normalizeDromPropertyQuery(String? code, String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) return '';

  if (code == 'front_rear') {
    if (RegExp(r'^(f|f\s*\(перед\)|перед|передний)$', caseSensitive: false)
        .hasMatch(trimmed)) {
      return 'перед';
    }
    if (RegExp(r'^(r|r\s*\(зад\)|зад|задний)$', caseSensitive: false)
        .hasMatch(trimmed)) {
      return 'зад';
    }
  }

  if (code == 'left_right') {
    if (RegExp(r'^(l|l\s*\(лево\)|лево|левый)$', caseSensitive: false)
        .hasMatch(trimmed)) {
      return 'лево';
    }
    if (RegExp(r'^(r|r\s*\(право\)|право|правый)$', caseSensitive: false)
        .hasMatch(trimmed)) {
      return 'право';
    }
  }

  return trimmed;
}

bool _hasValue(String? value) =>
    value != null && value.trim().isNotEmpty && value.trim() != '—';

/// Форматирует полную текстовую сводку о запчасти для копирования в буфер обмена.
String formatPartInfoForClipboard(Part part) {
  final buffer = StringBuffer();
  buffer.writeln(part.name);
  if (part.price > 0) {
    buffer.writeln('Цена: ${part.price.toStringAsFixed(0)} ₽');
  }
  buffer.writeln(
    part.quantity > 0 ? 'В наличии: ${part.quantity} шт.' : 'Нет в наличии',
  );
  if (part.category.isNotEmpty) buffer.writeln('Категория: ${part.category}');
  if (_hasValue(part.brand)) buffer.writeln('Бренд: ${part.brand}');
  if (_hasValue(part.model)) buffer.writeln('Модель: ${part.model}');
  if (_hasValue(part.bodyBrand)) {
    buffer.writeln('Марка кузова: ${part.bodyBrand}');
  }
  if (_hasValue(part.engineBrand)) {
    buffer.writeln('Двигатель: ${part.engineBrand}');
  }
  if (_hasValue(part.carReleaseDate)) {
    buffer.writeln('Год выпуска: ${part.carReleaseDate}');
  }
  if (_hasValue(part.vin)) buffer.writeln('VIN / Кузов: ${part.vin}');
  if (_hasValue(part.number)) buffer.writeln('Номер: ${part.number}');
  if (_hasValue(part.oemCode)) buffer.writeln('OEM: ${part.oemCode}');
  if (_hasValue(part.manufacturerCode)) {
    buffer.writeln('Код производителя: ${part.manufacturerCode}');
  }
  if (_hasValue(part.manufacturer)) {
    buffer.writeln('Производитель: ${part.manufacturer}');
  }
  if (_hasValue(part.condition)) buffer.writeln('Состояние: ${part.condition}');
  if (_hasValue(part.defect)) buffer.writeln('Дефект: ${part.defect}');
  if (_hasValue(part.transmission)) {
    buffer.writeln('Трансмиссия: ${part.transmission}');
  }
  if (_hasValue(part.transmissionModel)) {
    buffer.writeln('Модель КПП: ${part.transmissionModel}');
  }
  if (_hasValue(part.drive)) buffer.writeln('Привод: ${part.drive}');
  if (_hasValue(part.color)) buffer.writeln('Цвет: ${part.color}');
  if (_hasValue(part.supplierCode)) {
    buffer.writeln('Код поставки: ${part.supplierCode}');
  }
  if (part.location.isNotEmpty) {
    buffer.writeln(
      'Склад: ${part.location}${part.address.isNotEmpty ? ' (${part.address})' : ''}',
    );
  }
  if (part.description != null && part.description!.trim().isNotEmpty) {
    buffer.writeln('\nОписание:\n${part.description!.trim()}');
  }
  return buffer.toString().trim();
}

/// Открывает поиск на baza.drom.ru во внешнем браузере или приложении Дром.
Future<bool> openBazaDromSearch(String query, [BuildContext? context]) async {
  final uri = buildBazaDromSearchUri(query);
  try {
    final launched = await launchUrl(
      uri,
      mode: LaunchMode.externalApplication,
    );
    if (!launched && context != null && context.mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Не удалось открыть Базу Дром'),
          behavior: SnackBarBehavior.floating,
        ),
      );
    }
    return launched;
  } catch (e) {
    if (context != null && context.mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text('Ошибка открытия Базы Дром: $e'),
          behavior: SnackBarBehavior.floating,
        ),
      );
    }
    return false;
  }
}
