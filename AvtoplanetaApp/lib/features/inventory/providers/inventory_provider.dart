import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../core/api/api_client.dart';
import '../../../core/api/api_endpoints.dart';
import '../../../core/models/part.dart';
import '../../../core/storage/cache_storage.dart';
import '../data/inventory_filter.dart';
export '../data/inventory_filter.dart';

final inventoryFilterProvider = StateProvider<InventoryFilter>(
  (ref) => const InventoryFilter(),
);

String _cleanPartNumber(String raw) =>
    raw.toLowerCase().replaceAll(RegExp(r'[^a-z0-9а-яё]+'), '');

String _normalizeCyrillicLookalikes(String raw) {
  const map = {
    'a': 'а',
    'c': 'с',
    'e': 'е',
    'k': 'к',
    'm': 'м',
    'o': 'о',
    'p': 'р',
    't': 'т',
    'x': 'х',
  };
  final buf = StringBuffer();
  for (final code in raw.trim().toLowerCase().runes) {
    final ch = String.fromCharCode(code);
    buf.write(map[ch] ?? ch);
  }
  return buf.toString();
}

bool _matchesCodeField(String? partVal, String filterVal) {
  final f = filterVal.trim().toLowerCase();
  if (f.isEmpty) return true;
  final p = partVal?.trim().toLowerCase() ?? '';
  if (p.isEmpty) return false;
  if (p == f) return true;
  final cleanF = _cleanPartNumber(f);
  if (cleanF.isEmpty) return false;
  return _cleanPartNumber(p) == cleanF;
}

bool _matchesExactField(String? partVal, String filterVal) {
  final f = filterVal.trim().toLowerCase();
  if (f.isEmpty) return true;
  final p = partVal?.trim().toLowerCase() ?? '';
  if (p.isEmpty) return false;
  return p == f;
}

bool _matchesTransmission(String? partVal, String filterVal) {
  final rawF = filterVal.trim().toLowerCase();
  if (rawF.isEmpty) return true;
  final rawP = partVal?.trim().toLowerCase() ?? '';
  if (rawP.isEmpty) return false;

  final f = _normalizeCyrillicLookalikes(rawF);
  final p = _normalizeCyrillicLookalikes(rawP);
  if (p == f) return true;

  if (f == 'акпп' || f == 'акрр' || f == 'автомат' || f == 'ат' || rawF == 'at') {
    return p == 'акпп' ||
        p == 'акрр' ||
        p.startsWith('акпп ') ||
        p.startsWith('типтрон') ||
        p == 'автомат' ||
        p == 'ат' ||
        rawP == 'at';
  }
  if (f == 'мкпп' || f == 'мкрр' || f == 'механика' || f == 'мт' || rawF == 'mt') {
    return p == 'мкпп' ||
        p == 'мкрр' ||
        p.startsWith('мкпп ') ||
        p == 'механика' ||
        p == 'мт' ||
        rawP == 'mt';
  }
  if (f == 'вариатор' || f == 'свт' || rawF == 'cvt') {
    return p == 'вариатор' ||
        p.startsWith('вариатор ') ||
        rawP == 'cvt' ||
        rawP.startsWith('cvt ');
  }
  if (f == 'роботизированная' ||
      f == 'робот' ||
      f == 'ркпп' ||
      f == 'ркрр' ||
      f == 'амт' ||
      rawF == 'amt') {
    return p.startsWith('робот') ||
        p == 'ркпп' ||
        rawP == 'dsg' ||
        rawP.startsWith('dsg ') ||
        f == 'амт' && (p == 'амт' || rawP == 'amt') ||
        p == 'амт';
  }
  if (rawF == 'dsg' || f == 'дсг') {
    return rawP == 'dsg' || rawP.startsWith('dsg ');
  }
  return false;
}

bool _matchesDrive(String? partVal, String filterVal) {
  final rawF = filterVal.trim().toLowerCase();
  if (rawF.isEmpty) return true;
  final rawP = partVal?.trim().toLowerCase() ?? '';
  if (rawP.isEmpty) return false;

  final f = _normalizeCyrillicLookalikes(rawF);
  final p = _normalizeCyrillicLookalikes(rawP);
  if (p == f) return true;

  if (f.startsWith('перед') || rawF == 'fwd') {
    return p == 'передний' ||
        p.startsWith('передний ') ||
        p.startsWith('перед ') ||
        rawP == 'fwd';
  }
  if (f.startsWith('зад') || rawF == 'rwd') {
    return p == 'задний' ||
        p.startsWith('задний ') ||
        p.startsWith('зад ') ||
        rawP == 'rwd';
  }
  if (f.startsWith('полн') || rawF == '4wd' || f == '4вд' || rawF == 'awd' || f == 'авд') {
    return p == 'полный' ||
        p.startsWith('полный ') ||
        rawP == '4wd' ||
        rawP.startsWith('4wd ') ||
        rawP == 'awd' ||
        rawP.startsWith('awd ');
  }
  return false;
}

bool _matchesContainsField(String? partVal, String filterVal) {
  final f = filterVal.trim().toLowerCase();
  if (f.isEmpty) return true;
  final p = partVal?.trim().toLowerCase() ?? '';
  if (p.isEmpty) return false;
  return p.contains(f);
}

bool _matchesCondition(String? partVal, String filterVal) {
  final value = filterVal.trim().toLowerCase();
  if (value.isEmpty) return true;
  final c = partVal?.trim().toLowerCase() ?? '';
  if (c.isEmpty) return false;

  final isBu = value == 'б/у' ||
      value == 'б.у.' ||
      value == 'б.у' ||
      value == 'бу' ||
      value == 'б у' ||
      value.contains('б/у') ||
      value.contains('б.у');
  final isNew = value.startsWith('нов') || value == 'new';

  if (isBu) {
    return c == 'бу' || c == 'б у' || c.contains('б/у') || c.contains('б.у');
  }
  if (isNew) {
    return c.contains('нов') || c == 'new';
  }
  return c.contains(value);
}

bool _matchesFrontRear(String? partVal, String filterVal) {
  if (partVal == null || partVal.trim().isEmpty) return false;
  final p = partVal.trim().toLowerCase();
  final f = filterVal.trim().toLowerCase();
  if (p == f) return true;

  if (f == 'перед' || f == 'передний' || f == 'f' || f == 'front' || f.startsWith('перед')) {
    return p == 'f' || p.startsWith('перед') || p == 'front' || p == 'f/r' || p == 'f / r' || p == 'перед / зад' || p == 'перед/зад';
  }
  if (f == 'зад' || f == 'задний' || f == 'r' || f == 'rear' || f.startsWith('зад')) {
    return p == 'r' || p.startsWith('зад') || p == 'rear' || p == 'f/r' || p == 'f / r' || p == 'перед / зад' || p == 'перед/зад';
  }
  if (f == 'перед / зад' || f == 'перед/зад' || f == 'f/r' || f == 'f / r') {
    return p == 'перед / зад' || p == 'перед/зад' || p == 'f/r' || p == 'f / r' || p == 'f' || p == 'r';
  }
  return false;
}

bool _matchesLeftRight(String? partVal, String filterVal) {
  if (partVal == null || partVal.trim().isEmpty) return false;
  final p = partVal.trim().toLowerCase();
  final f = filterVal.trim().toLowerCase();
  if (p == f) return true;

  if (f == 'право' || f == 'правый' || f == 'r' || f == 'right' || f.startsWith('прав')) {
    return p == 'r' || p.startsWith('прав') || p == 'right' || p == 'l/r' || p == 'l / r' || p == 'лево / право' || p == 'лево/право';
  }
  if (f == 'лево' || f == 'левый' || f == 'l' || f == 'left' || f.startsWith('лев')) {
    return p == 'l' || p.startsWith('лев') || p == 'left' || p == 'l/r' || p == 'l / r' || p == 'лево / право' || p == 'лево/право';
  }
  if (f == 'лево / право' || f == 'лево/право' || f == 'l/r' || f == 'l / r') {
    return p == 'лево / право' || p == 'лево/право' || p == 'l/r' || p == 'l / r' || p == 'l' || p == 'r';
  }
  return false;
}

bool _matchesTopBottom(String? partVal, String filterVal) {
  if (partVal == null || partVal.trim().isEmpty) return false;
  final p = partVal.trim().toLowerCase();
  final f = filterVal.trim().toLowerCase();
  if (p == f) return true;

  if (f == 'верх' || f == 'верхний' || f == 't' || f == 'u' || f == 'top' || f == 'upper' || f.startsWith('верх')) {
    return p == 't' || p == 'u' || p.startsWith('верх') || p == 'top' || p == 'upper' || p == 'верх / низ' || p == 'верх/низ';
  }
  if (f == 'низ' || f == 'нижний' || f == 'b' || f == 'l' || f == 'bottom' || f == 'lower' || f.startsWith('низ')) {
    return p == 'b' || p == 'l' || p.startsWith('низ') || p == 'bottom' || p == 'lower' || p == 'верх / низ' || p == 'верх/низ';
  }
  if (f == 'm' || f == 'mid' || f == 'middle' || f == 'center' || f == 'центр' || f.startsWith('серед') || f.startsWith('средн')) {
    return p == 'm' || p == 'mid' || p == 'middle' || p == 'center' || p == 'центр' || p.startsWith('серед') || p.startsWith('средн');
  }
  if (f == 'верх / низ' || f == 'верх/низ' || f == 't/b' || f == 'u/l') {
    return p == 'верх / низ' || p == 'верх/низ' || p == 't/b' || p == 'u/l' || p == 't' || p == 'b';
  }
  return false;
}

/// Локальная фильтрация списка запчастей (используется в оффлайн-режиме),
/// согласованная с семантикой бэкенда (`parts-service`).
@visibleForTesting
List<Part> filterPartsOffline(List<Part> parts, InventoryFilter filter) {
  var filteredList = parts;

  final searchTrimmed = filter.search.trim();
  if (searchTrimmed.isNotEmpty) {
    final fragments = searchTrimmed
        .split(RegExp(r'(?:\s+(?:или|or)\s+|[\,\n\r;|]+)', caseSensitive: false))
        .map((f) => f.trim().toLowerCase())
        .where((f) => f.isNotEmpty)
        .toList();

    filteredList = filteredList.where((p) {
      final name = p.name.trim().toLowerCase();
      final brand = p.brand?.trim().toLowerCase() ?? '';
      final model = p.model?.trim().toLowerCase() ?? '';
      final oem = p.oemCode?.trim().toLowerCase() ?? '';
      final number = p.number?.trim().toLowerCase() ?? '';
      final oemClean = _cleanPartNumber(oem);
      final numberClean = _cleanPartNumber(number);

      // Хотя бы один фрагмент должен совпасть (OR)
      return fragments.any((fragment) {
        final terms = fragment
            .split(RegExp(r'\s+'))
            .where((t) => t.isNotEmpty)
            .toList();
        if (terms.isEmpty) return true;

        // Внутри фрагмента все термины должны совпасть (AND)
        for (final term in terms) {
          final termClean = _cleanPartNumber(term);
          final inText = name.contains(term) ||
              brand.contains(term) ||
              model.contains(term) ||
              oem.contains(term) ||
              number.contains(term) ||
              (termClean.length >= 3 &&
                  (oemClean.contains(termClean) || numberClean.contains(termClean)));
          if (inText) continue;

          if ((term.startsWith('перед') || term == 'front') &&
              _matchesFrontRear(p.frontRear, 'перед')) {
            continue;
          }
          if ((term.startsWith('зад') || term == 'rear') &&
              _matchesFrontRear(p.frontRear, 'зад')) {
            continue;
          }
          if ((term.startsWith('прав') || term == 'right') &&
              _matchesLeftRight(p.leftRight, 'право')) {
            continue;
          }
          if ((term.startsWith('лев') || term == 'left') &&
              _matchesLeftRight(p.leftRight, 'лево')) {
            continue;
          }
          if ((term.startsWith('верх') || term == 'top' || term == 'upper') &&
              _matchesTopBottom(p.topBottom, 'верх')) {
            continue;
          }
          if ((term.startsWith('низ') || term == 'bottom' || term == 'lower') &&
              _matchesTopBottom(p.topBottom, 'низ')) {
            continue;
          }
          if ((term.startsWith('серед') || term.startsWith('средн') || term == 'mid' || term == 'middle') &&
              _matchesTopBottom(p.topBottom, 'середина')) {
            continue;
          }

          return false;
        }
        return true;
      });
    }).toList();
  }

  if (filter.category.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.category, filter.category))
        .toList();
  }
  if (filter.brand.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.brand, filter.brand))
        .toList();
  }
  if (filter.model.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.model, filter.model))
        .toList();
  }
  if (filter.location.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.location, filter.location))
        .toList();
  }
  if (filter.salesman.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.salesman, filter.salesman))
        .toList();
  }
  if (filter.status.trim().isNotEmpty) {
    final normStatus = filter.status.trim().toLowerCase();
    final isAvailable = normStatus == 'true' ||
        normStatus == 'active' ||
        normStatus == '1' ||
        normStatus == 'yes' ||
        normStatus == 'on';
    filteredList = filteredList
        .where((part) => part.isAvailable == isAvailable)
        .toList();
  }
  final normHasPhoto = filter.hasPhoto.trim().toLowerCase();
  if (normHasPhoto == 'with') {
    filteredList = filteredList
        .where((part) => part.photos.isNotEmpty)
        .toList();
  } else if (normHasPhoto == 'without') {
    filteredList = filteredList
        .where((part) => part.photos.isEmpty)
        .toList();
  }
  if (filter.number.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesCodeField(part.number, filter.number))
        .toList();
  }
  if (filter.oemCode.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesCodeField(part.oemCode, filter.oemCode))
        .toList();
  }
  if (filter.vin.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.vin, filter.vin))
        .toList();
  }
  if (filter.carReleasePeriod.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.carReleasePeriod, filter.carReleasePeriod))
        .toList();
  }
  if (filter.bodyBrand.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.bodyBrand, filter.bodyBrand))
        .toList();
  }
  if (filter.engineBrand.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.engineBrand, filter.engineBrand))
        .toList();
  }
  if (filter.carReleaseDate.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.carReleaseDate, filter.carReleaseDate))
        .toList();
  }
  if (filter.transmission.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesTransmission(part.transmission, filter.transmission))
        .toList();
  }
  if (filter.drive.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesDrive(part.drive, filter.drive))
        .toList();
  }
  if (filter.condition.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesCondition(part.condition, filter.condition))
        .toList();
  }
  if (filter.manufacturer.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.manufacturer, filter.manufacturer))
        .toList();
  }
  if (filter.defect.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.defect, filter.defect))
        .toList();
  }
  if (filter.color.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.color, filter.color))
        .toList();
  }
  if (filter.address.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.address, filter.address))
        .toList();
  }
  if (filter.minPrice.trim().isNotEmpty) {
    final minP = double.tryParse(filter.minPrice.trim());
    if (minP != null) {
      filteredList = filteredList.where((p) => p.price >= minP).toList();
    }
  }
  if (filter.maxPrice.trim().isNotEmpty) {
    final maxP = double.tryParse(filter.maxPrice.trim());
    if (maxP != null) {
      filteredList = filteredList.where((p) => p.price <= maxP).toList();
    }
  }
  if (filter.minQuantity.trim().isNotEmpty) {
    final minQ = int.tryParse(filter.minQuantity.trim());
    if (minQ != null) {
      filteredList = filteredList.where((p) => p.quantity >= minQ).toList();
    }
  }
  if (filter.maxQuantity.trim().isNotEmpty) {
    final maxQ = int.tryParse(filter.maxQuantity.trim());
    if (maxQ != null) {
      filteredList = filteredList.where((p) => p.quantity <= maxQ).toList();
    }
  }
  if (filter.frontRear.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesFrontRear(part.frontRear, filter.frontRear))
        .toList();
  }
  if (filter.leftRight.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesLeftRight(part.leftRight, filter.leftRight))
        .toList();
  }
  if (filter.topBottom.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesTopBottom(part.topBottom, filter.topBottom))
        .toList();
  }
  if (filter.manufacturerCode.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesCodeField(part.manufacturerCode, filter.manufacturerCode))
        .toList();
  }
  if (filter.supplierCode.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesExactField(part.supplierCode, filter.supplierCode))
        .toList();
  }
  if (filter.transmissionModel.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.transmissionModel, filter.transmissionModel))
        .toList();
  }
  if (filter.wearPercentage.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.wearPercentage, filter.wearPercentage))
        .toList();
  }
  if (filter.season.trim().isNotEmpty) {
    final value = filter.season.trim().toLowerCase();
    final stem = value.length > 3 ? value.substring(0, 3) : value;
    filteredList = filteredList
        .where((part) {
          final s = part.season?.trim().toLowerCase();
          if (s == null || s.isEmpty) return false;
          return s.contains(value) || s.contains(stem);
        })
        .toList();
  }
  if (filter.diameter.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.diameter, filter.diameter))
        .toList();
  }
  if (filter.width.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.width, filter.width))
        .toList();
  }
  if (filter.profile.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.profile, filter.profile))
        .toList();
  }
  if (filter.tireQuantity.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.tireQuantity, filter.tireQuantity))
        .toList();
  }
  if (filter.drilling.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.drilling, filter.drilling))
        .toList();
  }
  if (filter.offset.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.offset, filter.offset))
        .toList();
  }
  if (filter.centerHoleDiameter.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.centerHoleDiameter, filter.centerHoleDiameter))
        .toList();
  }
  if (filter.tireModel.trim().isNotEmpty) {
    filteredList = filteredList
        .where((part) => _matchesContainsField(part.tireModel, filter.tireModel))
        .toList();
  }

  return filteredList;
}

Future<InventoryResponse> _fetchInventoryFromApi(
  InventoryFilter filter,
  Map<String, dynamic> params,
) async {
  final response = await apiClient.dio.get(
    '/api/v1/inventory',
    queryParameters: params,
  );

  final responseData = response.data;
  final list = responseData is List
      ? responseData
      : responseData is Map && responseData['parts'] is List
      ? responseData['parts'] as List
      : const [];
  final parts = list
      .map((e) => Part.fromJson(e as Map<String, dynamic>))
      .toList();

  final effectiveLimit = filter.pageSize == 'all'
      ? 20
      : (int.tryParse(filter.pageSize) ?? 20);
  final nextCursor = responseData is Map
      ? (responseData['next_cursor'] ?? responseData['nextCursor'])?.toString() ?? ''
      : '';
  final hasMore = responseData is Map
      ? (responseData['has_more'] == true || responseData['hasMore'] == true) &&
          nextCursor.isNotEmpty
      : false;
  final total = responseData is Map
      ? (responseData['total'] as num?)?.toInt() ?? parts.length
      : parts.length;

  return InventoryResponse(
    parts: parts,
    total: total,
    limit: effectiveLimit,
    nextCursor: nextCursor,
    hasMore: hasMore,
    isOffline: false,
  );
}

final inventoryProvider =
    FutureProvider.family<InventoryResponse, InventoryFilter>((
      ref,
      filter,
    ) async {
      final params = filter.toQueryParameters();

      try {
        try {
          return await _fetchInventoryFromApi(filter, params);
        } catch (firstErr) {
          if (ApiClient.isTransientNetworkError(firstErr)) {
            // При выходе телефона из сна или переключении Wi-Fi/LTE модему требуется ~500 мс:
            // выполняем 1 быстрый повтор перед переходом в оффлайн-режим.
            await Future<void>.delayed(const Duration(milliseconds: 600));
            return await _fetchInventoryFromApi(filter, params);
          }
          rethrow;
        }
      } catch (e) {
        // Переходим в оффлайн-кэш ТОЛЬКО при реальных сетевых сбоях
        if (!ApiClient.isTransientNetworkError(e)) {
          rethrow;
        }

        final cachedList = CacheStorage.getPartsCache();
        if (cachedList != null) {
          final parsedList = cachedList
              .map((e) => Part.fromJson(Map<String, dynamic>.from(e as Map)))
              .toList();

          final filteredList = filterPartsOffline(parsedList, filter);

          // Локальная курсорная пагинация в оффлайн-режиме
          final effectiveLimit = filter.pageSize == 'all'
              ? 20
              : (int.tryParse(filter.pageSize) ?? 20);
          final parsedStart = filter.cursor.startsWith('offline:')
              ? (int.tryParse(filter.cursor.substring(8)) ?? 0)
              : 0;
          final start = parsedStart < 0 ? 0 : parsedStart;
          final end = start + effectiveLimit;
          final partsPage = start >= filteredList.length
              ? <Part>[]
              : filteredList.sublist(
                  start,
                  end > filteredList.length ? filteredList.length : end,
                );
          final hasMoreOffline = end < filteredList.length;

          return InventoryResponse(
            parts: partsPage,
            total: filteredList.length,
            limit: effectiveLimit,
            nextCursor: hasMoreOffline ? 'offline:$end' : '',
            hasMore: hasMoreOffline,
            isOffline: true,
          );
        }
        rethrow;
      }
    });

// Провайдер для одной запчасти с поддержкой локального поиска при оффлайне
final partProvider = FutureProvider.family<Part, int>((ref, id) async {
  try {
    try {
      final response = await apiClient.dio.get('/api/v1/parts/item/$id');
      return Part.fromJson(response.data as Map<String, dynamic>);
    } catch (firstErr) {
      if (ApiClient.isTransientNetworkError(firstErr)) {
        await Future<void>.delayed(const Duration(milliseconds: 500));
        final response = await apiClient.dio.get('/api/v1/parts/item/$id');
        return Part.fromJson(response.data as Map<String, dynamic>);
      }
      rethrow;
    }
  } catch (e) {
    if (!ApiClient.isTransientNetworkError(e)) {
      rethrow;
    }
    // В оффлайне пробуем найти деталь в сохраненном кэше
    final cachedList = CacheStorage.getPartsCache();
    if (cachedList != null) {
      try {
        final match = cachedList
            .map((e) => Part.fromJson(Map<String, dynamic>.from(e as Map)))
            .firstWhere((p) => p.id == id);
        return match;
      } catch (_) {
        // не нашли деталь с таким id в кэше
      }
    }
    rethrow;
  }
});

/// Список названий полок склада для выпадающего списка
final shelvesProvider = FutureProvider<List<String>>((ref) async {
  try {
    final response = await apiClient.dio.get(ApiEndpoints.shelves);
    final data = response.data;
    if (data is Map && data['shelves'] is List) {
      final list = data['shelves'] as List;
      return list.map((item) {
        if (item is Map) return item['name']?.toString() ?? '';
        return item.toString();
      }).where((s) => s.isNotEmpty).toList();
    }
    return <String>[];
  } catch (_) {
    return <String>[];
  }
});
