import 'dart:io';
import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_lucide/flutter_lucide.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:cached_network_image/cached_network_image.dart';
import 'package:go_router/go_router.dart';
import 'package:image_picker/image_picker.dart';
import 'package:intl/intl.dart';
import 'package:qr_flutter/qr_flutter.dart';
import '../../../core/api/api_client.dart';
import '../../../core/api/api_endpoints.dart';
import '../../../core/utils/drom_search.dart';
import '../../../core/utils/qr_signer.dart';
import '../widgets/part_context_sheet.dart';
import '../widgets/photo_viewer_dialog.dart';
import 'package:share_plus/share_plus.dart';
import '../../../app/theme.dart';
import '../../../core/models/part.dart';
import '../providers/inventory_provider.dart';
import '../../auth/providers/auth_provider.dart';
import '../../orders/widgets/part_order_sheet.dart';
import '../widgets/photo_editor_screen.dart';

class PartDetailScreen extends ConsumerStatefulWidget {
  final int id;
  const PartDetailScreen({super.key, required this.id});

  @override
  ConsumerState<PartDetailScreen> createState() => _PartDetailScreenState();
}

class _PartDetailScreenState extends ConsumerState<PartDetailScreen> {
  int _carouselIndex = 0;
  bool _isDuplicating = false;

  @override
  Widget build(BuildContext context) {
    final partAsync = ref.watch(partProvider(widget.id));
    final user = ref.watch(authProvider).valueOrNull;

    // Читаем текущий оффлайн статус из фильтрованного списка
    final filter = ref.watch(inventoryFilterProvider);
    final inventoryAsync = ref.watch(inventoryProvider(filter));
    final isOffline = inventoryAsync.valueOrNull?.isOffline ?? false;

    return Scaffold(
      appBar: AppBar(
        title: const Text('Запчасть'),
        actions: [
          partAsync.maybeWhen(
            data: (part) => Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (user?.isOperator == true)
                  IconButton(
                    tooltip: part.photos.isNotEmpty
                        ? 'Редактировать фото (маркер, размытие, обрезка)'
                        : 'Сделать или добавить фото',
                    icon: Icon(
                      part.photos.isNotEmpty ? LucideIcons.wand_sparkles : LucideIcons.camera,
                      color: part.photos.isNotEmpty ? AppTheme.accentPurple : AppTheme.primaryColor,
                    ),
                    onPressed: isOffline
                        ? () => ScaffoldMessenger.of(context).showSnackBar(
                              const SnackBar(content: Text('В оффлайн-режиме редактирование недоступно')),
                            )
                        : () async {
                            if (part.photos.isEmpty) {
                              await _addPhoto(part);
                            } else {
                              final idx = _carouselIndex.clamp(0, part.photos.length - 1);
                              await PhotoEditorScreen.show(
                                context,
                                imageUrl: apiClient.resolveUrl(part.photos[idx]),
                                partId: part.id,
                                photoPathToReplace: part.photos[idx],
                              );
                              ref.invalidate(partProvider(part.id));
                              ref.invalidate(inventoryProvider);
                            }
                          },
                  ),
                if (part.photos.isNotEmpty)
                  IconButton(
                    tooltip: 'Поделиться фото',
                    icon: const Icon(LucideIcons.share_2),
                    onPressed: () {
                      final idx = _carouselIndex.clamp(0, part.photos.length - 1);
                      final url = apiClient.resolveUrl(part.photos[idx]);
                      final uri = Uri.tryParse(url);
                      if (uri != null) {
                        SharePlus.instance.share(ShareParams(uri: uri, subject: part.name));
                      }
                    },
                  ),
              ],
            ),
            orElse: () => const SizedBox.shrink(),
          ),
          partAsync.maybeWhen(
            data: (part) => IconButton(
              icon: const Icon(LucideIcons.copy),
              tooltip: 'Скопировать информацию о запчасти',
              onPressed: () => _copyPartDetails(part),
            ),
            orElse: () => const SizedBox.shrink(),
          ),
          partAsync.maybeWhen(
            data: (part) => IconButton(
              icon: _isDuplicating
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(LucideIcons.copy_plus),
              tooltip: 'Дублировать запчасть (без фото)',
              onPressed: isOffline || _isDuplicating
                  ? () => ScaffoldMessenger.of(context).showSnackBar(
                      SnackBar(
                        content: Text(isOffline
                            ? 'В оффлайн-режиме дублирование недоступно'
                            : 'Создание дубликата...'),
                      ),
                    )
                  : () => _confirmAndDuplicatePart(part),
            ),
            orElse: () => const SizedBox.shrink(),
          ),
          if (user?.isOperator == true)
            IconButton(
              icon: const Icon(LucideIcons.pencil),
              tooltip: 'Редактировать параметры запчасти',
              onPressed: isOffline
                  ? () => ScaffoldMessenger.of(context).showSnackBar(
                      const SnackBar(
                        content: Text(
                          'В оффлайн-режиме редактирование недоступно',
                        ),
                      ),
                    )
                  : () => context.go('/inventory/edit/${widget.id}'),
            ),
        ],
      ),
      body: partAsync.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (e, _) {
          String msg = 'Не удалось загрузить данные запчасти';
          if (e is DioException && e.response?.statusCode == 401) {
            msg = 'Сессия устарела. Пожалуйста, выполните вход заново.';
          } else if (e is DioException &&
              (e.type == DioExceptionType.connectionError ||
                  e.type == DioExceptionType.connectionTimeout)) {
            msg = 'Нет соединения с сервером';
          }
          return Center(
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  const Icon(LucideIcons.circle_alert,
                      size: 48, color: Colors.orangeAccent),
                  const SizedBox(height: 12),
                  Text(
                    msg,
                    textAlign: TextAlign.center,
                    style:
                        const TextStyle(color: Colors.white70, fontSize: 15),
                  ),
                  const SizedBox(height: 16),
                  ElevatedButton.icon(
                    onPressed: () => ref.invalidate(partProvider(widget.id)),
                    icon: const Icon(LucideIcons.refresh_cw),
                    label: const Text('Повторить'),
                  ),
                ],
              ),
            ),
          );
        },
        data: (part) {
          String formatFrontRear(String? v) {
            if (!_notEmpty(v)) return '—';
            final upper = v!.trim().toUpperCase();
            if (upper == 'F') return 'F (Перед)';
            if (upper == 'R') return 'R (Зад)';
            return v;
          }
          String formatLeftRight(String? v) {
            if (!_notEmpty(v)) return '—';
            final upper = v!.trim().toUpperCase();
            if (upper == 'L') return 'L (Лево)';
            if (upper == 'R') return 'R (Право)';
            return v;
          }

          final partDromQuery = buildBazaDromPartQuery(part);

          return RefreshIndicator(
            onRefresh: () async {
              ref.invalidate(partProvider(widget.id));
              await ref.read(partProvider(widget.id).future);
            },
            child: SingleChildScrollView(
              physics: const AlwaysScrollableScrollPhysics(),
              padding: const EdgeInsets.fromLTRB(16, 16, 16, 100),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  // Галерея фото
                  if (part.photos.isNotEmpty)
                    SizedBox(
                      height: 220,
                      child: Stack(
                        children: [
                          PageView.builder(
                            itemCount: part.photos.length,
                            onPageChanged: (idx) => setState(() => _carouselIndex = idx),
                            itemBuilder: (_, i) => GestureDetector(
                              onTap: () => PhotoViewerDialog.show(
                                context,
                                photos: part.photos,
                                initialIndex: i,
                                title: part.name,
                                partId: part.id,
                              ),
                              child: ClipRRect(
                                borderRadius: BorderRadius.circular(12),
                                child: CachedNetworkImage(
                                  imageUrl: apiClient.resolveUrl(part.photos[i]),
                                  fit: BoxFit.cover,
                                  placeholder: (ctx, url) => Container(
                                    color: AppTheme.cardColor,
                                    child: const Icon(
                                      LucideIcons.image,
                                      size: 64,
                                      color: Colors.white24,
                                    ),
                                  ),
                                  errorWidget: (ctx, url, err) => Container(
                                    color: AppTheme.cardColor,
                                    child: const Icon(
                                      LucideIcons.image_off,
                                      size: 64,
                                      color: Colors.white24,
                                    ),
                                  ),
                                ),
                              ),
                            ),
                          ),
                          // Индикатор индекса фото
                          if (part.photos.length > 1)
                            Positioned(
                              bottom: 8,
                              left: 8,
                              child: Container(
                                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                                decoration: BoxDecoration(
                                  color: Colors.black54,
                                  borderRadius: BorderRadius.circular(12),
                                ),
                                child: Text(
                                  '${_carouselIndex + 1} / ${part.photos.length}',
                                  style: const TextStyle(
                                    color: Colors.white,
                                    fontSize: 11,
                                    fontWeight: FontWeight.bold,
                                  ),
                                ),
                              ),
                            ),
                          // Кнопки управления фото (Редактировать и Увеличить)
                          Positioned(
                            bottom: 8,
                            right: 8,
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                if (user?.isOperator == true) ...[
                                  GestureDetector(
                                    onTap: isOffline
                                        ? () => ScaffoldMessenger.of(context).showSnackBar(
                                              const SnackBar(content: Text('В оффлайн-режиме редактирование недоступно')),
                                            )
                                        : () async {
                                            final idx = _carouselIndex.clamp(0, part.photos.length - 1);
                                            await PhotoEditorScreen.show(
                                              context,
                                              imageUrl: apiClient.resolveUrl(part.photos[idx]),
                                              partId: part.id,
                                              photoPathToReplace: part.photos[idx],
                                            );
                                          },
                                    child: Container(
                                      padding: const EdgeInsets.symmetric(
                                        horizontal: 10,
                                        vertical: 5,
                                      ),
                                      decoration: BoxDecoration(
                                        color: AppTheme.primaryColor.withValues(alpha: 0.92),
                                        borderRadius: BorderRadius.circular(16),
                                        boxShadow: const [BoxShadow(color: Colors.black45, blurRadius: 4)],
                                      ),
                                      child: const Row(
                                        mainAxisSize: MainAxisSize.min,
                                        children: [
                                          Icon(LucideIcons.wand_sparkles, size: 14, color: Colors.white),
                                          SizedBox(width: 4),
                                          Text(
                                            'Редактировать',
                                            style: TextStyle(
                                              color: Colors.white,
                                              fontSize: 11,
                                              fontWeight: FontWeight.w600,
                                            ),
                                          ),
                                        ],
                                      ),
                                    ),
                                  ),
                                  const SizedBox(width: 6),
                                ],
                                GestureDetector(
                                  onTap: () => PhotoViewerDialog.show(
                                    context,
                                    photos: part.photos,
                                    initialIndex: _carouselIndex,
                                    title: part.name,
                                    partId: part.id,
                                  ),
                                  child: Container(
                                    padding: const EdgeInsets.symmetric(
                                      horizontal: 10,
                                      vertical: 5,
                                    ),
                                    decoration: BoxDecoration(
                                      color: Colors.black54,
                                      borderRadius: BorderRadius.circular(16),
                                      boxShadow: const [BoxShadow(color: Colors.black45, blurRadius: 4)],
                                    ),
                                    child: const Row(
                                      mainAxisSize: MainAxisSize.min,
                                      children: [
                                        Icon(LucideIcons.zoom_in, size: 14, color: Colors.white),
                                        SizedBox(width: 4),
                                        Text(
                                          'Увеличить',
                                          style: TextStyle(
                                            color: Colors.white,
                                            fontSize: 11,
                                            fontWeight: FontWeight.w600,
                                          ),
                                        ),
                                      ],
                                    ),
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ],
                      ),
                    )
                  else
                    InkWell(
                      onTap: isOffline || user?.isOperator != true ? null : () => _addPhoto(part),
                      borderRadius: BorderRadius.circular(16),
                      child: Container(
                        height: 160,
                        decoration: BoxDecoration(
                          color: AppTheme.cardColor,
                          borderRadius: BorderRadius.circular(16),
                          border: Border.all(color: AppTheme.borderColor),
                        ),
                        child: Center(
                          child: Column(
                            mainAxisAlignment: MainAxisAlignment.center,
                            children: [
                              const Icon(
                                LucideIcons.camera,
                                size: 48,
                                color: AppTheme.primaryColor,
                              ),
                              const SizedBox(height: 10),
                              Text(
                                user?.isOperator == true
                                    ? 'Нажмите, чтобы сделать или добавить фото'
                                    : 'Нет фотографии',
                                style: const TextStyle(
                                  color: Colors.white70,
                                  fontSize: 13,
                                  fontWeight: FontWeight.w500,
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ),
                  const SizedBox(height: 16),
                  InkWell(
                    borderRadius: BorderRadius.circular(10),
                    onTap: () => showPartContextSheet(
                      context,
                      part: part,
                      target: PartPropertyTarget(
                        label: 'Название',
                        value: part.name,
                        code: 'name',
                      ),
                    ),
                    onLongPress: () => showPartContextSheet(
                      context,
                      part: part,
                      target: PartPropertyTarget(
                        label: 'Название',
                        value: part.name,
                        code: 'name',
                      ),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(vertical: 2),
                      child: Text(
                        part.name,
                        style: Theme.of(context).textTheme.titleLarge?.copyWith(
                          color: Colors.white,
                          fontWeight: FontWeight.bold,
                        ),
                      ),
                    ),
                  ),
                  const SizedBox(height: 10),
                  Row(
                    children: [
                      InkWell(
                        borderRadius: BorderRadius.circular(10),
                        onTap: part.price > 0
                            ? () => _copyFieldValue('Цена', part.price.toStringAsFixed(0))
                            : null,
                        onLongPress: part.price > 0
                            ? () => showPartContextSheet(
                                  context,
                                  part: part,
                                  target: PartPropertyTarget(
                                    label: 'Цена',
                                    value: part.price.toStringAsFixed(0),
                                    code: 'price',
                                    searchable: false,
                                  ),
                                )
                            : null,
                        child: Padding(
                          padding: const EdgeInsets.symmetric(vertical: 2, horizontal: 2),
                          child: Text(
                            part.price > 0
                                ? '${part.price.toStringAsFixed(0)} ₽'
                                : 'отсутствует',
                            style: TextStyle(
                              color: part.price > 0 ? AppTheme.primaryColor : AppTheme.warningColor,
                              fontSize: part.price > 0 ? 26 : 18,
                              fontWeight: FontWeight.w800,
                            ),
                          ),
                        ),
                      ),
                      const Spacer(),
                      _statusChip(part.quantity),
                    ],
                  ),
                  const SizedBox(height: 16),
                  _section('Основная информация', [
                    if (part.category.isNotEmpty) _row(part, 'Категория', part.category, code: 'category'),
                    if (part.brand != null) _row(part, 'Бренд', part.brand!, code: 'brand'),
                    if (part.model != null) _row(part, 'Модель', part.model!, code: 'model'),
                    if (part.bodyBrand != null) _row(part, 'Марка кузова', part.bodyBrand!, code: 'body_brand'),
                  ]),
                  _section('Автомобиль', [
                    if (_notEmpty(part.engineBrand)) _row(part, 'Марка двигателя', part.engineBrand!, code: 'engine_brand'),
                    if (_notEmpty(part.carReleaseDate)) _row(part, 'Год выпуска', part.carReleaseDate!, code: 'car_release_date'),
                    if (_notEmpty(part.vin)) _row(part, 'VIN / Кузов', part.vin!, code: 'vin'),
                    if (_notEmpty(part.carReleasePeriod)) _row(part, 'Период выпуска', part.carReleasePeriod!, code: 'car_release_period'),
                    if (_notEmpty(part.transmission)) _row(part, 'Тип трансмиссии', part.transmission!, code: 'transmission'),
                    if (_notEmpty(part.transmissionModel)) _row(part, 'Модель трансмиссии', part.transmissionModel!, code: 'transmission_model'),
                    if (_notEmpty(part.drive)) _row(part, 'Привод', part.drive!, code: 'drive'),
                  ]),
                  _section('Параметры детали', [
                    if (_notEmpty(part.frontRear)) _row(part, 'Перед / зад', formatFrontRear(part.frontRear), code: 'front_rear'),
                    if (_notEmpty(part.leftRight)) _row(part, 'Лево / право', formatLeftRight(part.leftRight), code: 'left_right'),
                    if (_notEmpty(part.topBottom)) _row(part, 'Верх / низ', part.topBottom!, code: 'top_bottom'),
                    if (_notEmpty(part.number)) _row(part, 'Номер детали', part.number!, code: 'number'),
                    if (_notEmpty(part.manufacturer)) _row(part, 'Производитель', part.manufacturer!, code: 'manufacturer'),
                    if (_notEmpty(part.manufacturerCode)) _row(part, 'Код производителя', part.manufacturerCode!, code: 'manufacturer_code'),
                    if (_notEmpty(part.color)) _row(part, 'Цвет', part.color!, code: 'color'),
                    if (_notEmpty(part.condition)) _row(part, 'Состояние', part.condition!, code: 'condition'),
                    if (_notEmpty(part.defect)) _row(part, 'Дефект', part.defect!, code: 'defect'),
                  ]),
                  if (_notEmpty(part.wearPercentage) ||
                      _notEmpty(part.season) ||
                      _notEmpty(part.diameter) ||
                      _notEmpty(part.width) ||
                      _notEmpty(part.profile) ||
                      _notEmpty(part.tireQuantity) ||
                      _notEmpty(part.drilling) ||
                      _notEmpty(part.offset) ||
                      _notEmpty(part.centerHoleDiameter) ||
                      _notEmpty(part.tireModel))
                    _section('Колеса и шины', [
                      if (_notEmpty(part.wearPercentage)) _row(part, 'Износ', '${part.wearPercentage}%', code: 'wear_percentage'),
                      if (_notEmpty(part.season)) _row(part, 'Сезон', part.season!, code: 'season'),
                      if (_notEmpty(part.diameter)) _row(part, 'Диаметр', part.diameter!, code: 'diameter'),
                      if (_notEmpty(part.width)) _row(part, 'Ширина', part.width!, code: 'width'),
                      if (_notEmpty(part.profile)) _row(part, 'Профиль', part.profile!, code: 'profile'),
                      if (_notEmpty(part.tireQuantity)) _row(part, 'Количество шин', part.tireQuantity!, code: 'tire_quantity'),
                      if (_notEmpty(part.drilling)) _row(part, 'Сверловка', part.drilling!, code: 'drilling'),
                      if (_notEmpty(part.offset)) _row(part, 'Вылет', part.offset!, code: 'offset'),
                      if (_notEmpty(part.centerHoleDiameter)) _row(part, 'ЦО', part.centerHoleDiameter!, code: 'center_hole_diameter'),
                      if (_notEmpty(part.tireModel)) _row(part, 'Модель шины', part.tireModel!, code: 'tire_model'),
                    ]),
                if (_notEmpty(part.oemCode) || _notEmpty(part.supplierCode))
                  _section('Коды', [
                    if (_notEmpty(part.oemCode)) _row(part, 'OEM код', part.oemCode!, code: 'oem_code'),
                    if (_notEmpty(part.supplierCode))
                      _row(part, 'Код поставки', part.supplierCode!, code: 'supplier_code'),
                  ]),
                _section('Расположение', [
                  if (part.location.isNotEmpty) _row(part, 'Место', part.location, code: 'location'),
                  if (part.address.isNotEmpty) _row(part, 'Адрес склада', part.address, code: 'address'),
                  if (part.salesman != null) _row(part, 'Продавец', part.salesman!, code: 'salesman'),
                  if (part.createdAt != null)
                    _row(
                      part,
                      'Дата создания',
                      DateFormat('dd.MM.yyyy HH:mm').format(part.createdAt!.toLocal()),
                      code: 'created_at',
                    ),
                ]),
                if (part.description != null && part.description!.isNotEmpty)
                  _section('Описание', [
                    InkWell(
                      borderRadius: BorderRadius.circular(8),
                      onTap: () => _copyFieldValue('Описание', part.description!),
                      onLongPress: () => showPartContextSheet(
                        context,
                        part: part,
                        target: PartPropertyTarget(
                          label: 'Описание',
                          value: part.description!,
                          code: 'description',
                        ),
                      ),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(vertical: 2, horizontal: 2),
                        child: Text(
                          part.description!,
                          style: const TextStyle(color: Colors.white, height: 1.45, fontSize: 13),
                        ),
                      ),
                    ),
                  ]),
                _section('QR-код запчасти', [
                  Center(
                    child: Container(
                      margin: const EdgeInsets.symmetric(vertical: 8),
                      padding: const EdgeInsets.all(12),
                      decoration: BoxDecoration(
                        color: Colors.white,
                        borderRadius: BorderRadius.circular(16),
                      ),
                      child: QrImageView(
                        data: QrSigner.generateQrData(
                          partId: part.id,
                          createdAt: part.createdAt,
                        ),
                        version: QrVersions.auto,
                        size: 160.0,
                      ),
                    ),
                  ),
                  const Center(
                    child: Text(
                      'Отсканируйте код для быстрого поиска на складе',
                      style: TextStyle(color: AppTheme.mutedColor, fontSize: 11),
                    ),
                  ),
                ]),
                if (part.quantity <= 0)
                  Container(
                    margin: const EdgeInsets.symmetric(vertical: 12),
                    padding: const EdgeInsets.all(12),
                    decoration: BoxDecoration(
                      color: AppTheme.dangerColor.withValues(alpha: 0.12),
                      borderRadius: BorderRadius.circular(12),
                      border: Border.all(color: AppTheme.dangerColor.withValues(alpha: 0.4)),
                    ),
                    child: const Row(
                      children: [
                        Icon(LucideIcons.triangle_alert, color: AppTheme.dangerColor, size: 20),
                        SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            'Товар отсутствует на складе (количество ≤ 0). Оформление заказа заблокировано.',
                            style: TextStyle(
                              color: AppTheme.dangerColor,
                              fontWeight: FontWeight.w600,
                              fontSize: 12,
                            ),
                          ),
                        ),
                      ],
                    ),
                  )
                else
                  const SizedBox(height: 12),
                if (partDromQuery.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 10),
                    child: SizedBox(
                      width: double.infinity,
                      child: OutlinedButton.icon(
                        onPressed: () => openBazaDromSearch(partDromQuery, context),
                        icon: const Icon(LucideIcons.search, size: 18),
                        label: const Text('Найти запчасть в Базе Дром'),
                      ),
                    ),
                  ),
                Padding(
                  padding: const EdgeInsets.only(bottom: 10),
                  child: SizedBox(
                    width: double.infinity,
                    child: OutlinedButton.icon(
                      onPressed: () => _copyPartDetails(part),
                      icon: const Icon(LucideIcons.copy, size: 18),
                      label: const Text('Скопировать информацию о запчасти'),
                    ),
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.only(bottom: 10),
                  child: SizedBox(
                    width: double.infinity,
                    child: OutlinedButton.icon(
                      onPressed: isOffline || _isDuplicating
                          ? null
                          : () => _confirmAndDuplicatePart(part),
                      icon: _isDuplicating
                          ? const SizedBox(
                              width: 18,
                              height: 18,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(LucideIcons.copy_plus, size: 18),
                      label: Text(_isDuplicating
                          ? 'Создание дубликата...'
                          : 'Дублировать запчасть (без фото)'),
                    ),
                  ),
                ),
                SizedBox(
                  width: double.infinity,
                  child: FilledButton.icon(
                    onPressed: part.quantity > 0 && !isOffline
                        ? () async {
                            final created = await showPartOrderSheet(
                              context,
                              ref,
                              part,
                            );
                            if (created && context.mounted) {
                              ScaffoldMessenger.of(context).showSnackBar(
                                const SnackBar(content: Text('Заказ оформлен')),
                              );
                            }
                          }
                        : null,
                    icon: const Icon(LucideIcons.shopping_cart),
                    label: Text(
                      isOffline
                          ? 'Заказ недоступен оффлайн'
                          : part.quantity > 0
                          ? 'Оформить заказ'
                          : 'Нет в наличии',
                    ),
                  ),
                ),
              ],
            ),
          ),
        );
        },
      ),
    );
  }

  Widget _statusChip(int qty) => Container(
    padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
    decoration: BoxDecoration(
      color: qty > 0
          ? AppTheme.successColor.withValues(alpha: 0.15)
          : AppTheme.dangerColor.withValues(alpha: 0.15),
      borderRadius: BorderRadius.circular(10),
      border: Border.all(
        color: qty > 0
            ? AppTheme.successColor.withValues(alpha: 0.35)
            : AppTheme.dangerColor.withValues(alpha: 0.35),
      ),
    ),
    child: Text(
      qty > 0 ? '$qty шт. в наличии' : 'Нет в наличии',
      style: TextStyle(
        color: qty > 0 ? AppTheme.successColor : AppTheme.dangerColor,
        fontWeight: FontWeight.w700,
        fontSize: 12,
      ),
    ),
  );

  bool _notEmpty(String? value) => value != null && value.trim().isNotEmpty && value.trim() != '—';

  void _copyPartDetails(Part part) {
    final text = formatPartInfoForClipboard(part);
    Clipboard.setData(ClipboardData(text: text));
    HapticFeedback.lightImpact();
    if (mounted) {
      ScaffoldMessenger.of(context).hideCurrentSnackBar();
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Информация о запчасти скопирована в буфер обмена'),
          duration: Duration(seconds: 2),
          behavior: SnackBarBehavior.floating,
        ),
      );
    }
  }

  Future<void> _confirmAndDuplicatePart(Part part) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Дублировать запчасть?'),
        content: Text(
          'Будет создана новая запись для детали "${part.name}" со всеми характеристиками, но без фотографий.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: const Text('Отмена'),
          ),
          FilledButton.icon(
            icon: const Icon(LucideIcons.copy_plus, size: 16),
            onPressed: () => Navigator.pop(ctx, true),
            label: const Text('Дублировать'),
          ),
        ],
      ),
    );

    if (confirmed != true || !mounted) return;

    setState(() => _isDuplicating = true);

    try {
      final response = await apiClient.dio.post(
        ApiEndpoints.duplicatePart(part.id),
      );

      final newPartData = response.data;
      final newId = newPartData is Map<String, dynamic>
          ? (newPartData['id'] as num?)?.toInt()
          : null;

      // Автоматически переключаем фильтр на показ всех деталей (включая без фото),
      // чтобы новая запчасть не скрывалась фильтром hasPhoto=with
      ref.read(inventoryFilterProvider.notifier).update((f) => f.copyWith(hasPhoto: 'all'));
      ref.invalidate(inventoryProvider);

      if (mounted) {
        setState(() => _isDuplicating = false);
        if (newId != null) {
          ref.invalidate(partProvider(newId));
          // Сразу открываем созданную запчасть
          context.push('/inventory/part/$newId');
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text('Запчасть успешно продублирована (ID: $newId)'),
              duration: const Duration(seconds: 3),
              backgroundColor: AppTheme.successColor,
            ),
          );
        } else {
          ScaffoldMessenger.of(context).showSnackBar(
            const SnackBar(
              content: Text('Запчасть успешно продублирована'),
              duration: Duration(seconds: 3),
              backgroundColor: AppTheme.successColor,
            ),
          );
        }
      }
    } catch (e) {
      if (mounted) {
        setState(() => _isDuplicating = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Ошибка при дублировании запчасти: $e'),
            backgroundColor: AppTheme.dangerColor,
          ),
        );
      }
    }
  }

  void _copyFieldValue(String label, String value) {
    Clipboard.setData(ClipboardData(text: value));
    HapticFeedback.selectionClick();
    if (mounted) {
      ScaffoldMessenger.of(context).hideCurrentSnackBar();
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text('$label скопирован: $value'),
          duration: const Duration(seconds: 2),
          behavior: SnackBarBehavior.floating,
        ),
      );
    }
  }

  Widget _section(String title, List<Widget> children) => children.isEmpty
      ? const SizedBox.shrink()
      : Container(
          margin: const EdgeInsets.only(bottom: 12),
          padding: const EdgeInsets.all(14),
          decoration: BoxDecoration(
            color: AppTheme.cardColor,
            borderRadius: BorderRadius.circular(18),
            border: Border.all(color: AppTheme.borderColor),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title.toUpperCase(),
                style: const TextStyle(
                  color: AppTheme.mutedColor,
                  fontSize: 11,
                  fontWeight: FontWeight.w700,
                  letterSpacing: 0.8,
                ),
              ),
              const SizedBox(height: 10),
              ...children,
            ],
          ),
        );

  Widget _row(
    Part part,
    String label,
    String value, {
    String? code,
    bool searchable = true,
  }) =>
      InkWell(
        onTap: () => _copyFieldValue(label, value),
        onLongPress: () => showPartContextSheet(
          context,
          part: part,
          target: PartPropertyTarget(
            label: label,
            value: value,
            code: code,
            searchable: searchable,
          ),
        ),
        borderRadius: BorderRadius.circular(8),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 4, horizontal: 4),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              SizedBox(
                width: 140,
                child: Text(
                  label,
                  style: const TextStyle(color: AppTheme.mutedColor, fontSize: 13),
                ),
              ),
              Expanded(
                child: Row(
                  children: [
                    Expanded(
                      child: Text(
                        value,
                        style: const TextStyle(color: Colors.white, fontSize: 13, fontWeight: FontWeight.w500),
                      ),
                    ),
                    const SizedBox(width: 4),
                    InkWell(
                      borderRadius: BorderRadius.circular(6),
                      onTap: () => showPartContextSheet(
                        context,
                        part: part,
                        target: PartPropertyTarget(
                          label: label,
                          value: value,
                          code: code,
                          searchable: searchable,
                        ),
                      ),
                      child: const Padding(
                        padding: EdgeInsets.all(4),
                        child: Icon(
                          LucideIcons.ellipsis_vertical,
                          size: 14,
                          color: AppTheme.mutedColor,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      );

  Future<void> _addPhoto(Part part) async {
    final filter = ref.read(inventoryFilterProvider);
    final isOffline = ref.read(inventoryProvider(filter)).valueOrNull?.isOffline ?? false;
    if (isOffline) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('В оффлайн-режиме добавление фото недоступно')),
      );
      return;
    }

    final source = await showModalBottomSheet<ImageSource>(
      context: context,
      backgroundColor: AppTheme.cardColor,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
      ),
      builder: (ctx) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              ListTile(
                leading: const Icon(LucideIcons.camera, color: AppTheme.primaryColor),
                title: const Text('Сделать снимок на камеру'),
                onTap: () => Navigator.pop(ctx, ImageSource.camera),
              ),
              ListTile(
                leading: const Icon(LucideIcons.image, color: AppTheme.primaryColor),
                title: const Text('Выбрать из галереи'),
                onTap: () => Navigator.pop(ctx, ImageSource.gallery),
              ),
            ],
          ),
        ),
      ),
    );

    if (source == null || !mounted) return;

    try {
      final picker = ImagePicker();
      final picked = await picker.pickImage(source: source, imageQuality: 90);
      if (picked == null || !mounted) return;

      final file = File(picked.path);
      await PhotoEditorScreen.show(
        context,
        imageFile: file,
        partId: part.id,
      );
      ref.invalidate(partProvider(part.id));
      ref.invalidate(inventoryProvider);
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Ошибка выбора фото: $e'),
            backgroundColor: AppTheme.dangerColor,
          ),
        );
      }
    }
  }
}
