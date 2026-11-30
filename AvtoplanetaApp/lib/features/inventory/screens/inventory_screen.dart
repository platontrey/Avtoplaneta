import 'dart:async';
import 'package:flutter/material.dart';
import 'package:flutter_lucide/flutter_lucide.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:cached_network_image/cached_network_image.dart';
import 'package:mobile_scanner/mobile_scanner.dart';
import 'package:flutter/services.dart';
import '../../../app/theme.dart';
import '../../../core/api/api_client.dart';
import '../../../core/models/part.dart';
import '../../../core/utils/formatters.dart';
import '../../../core/utils/qr_signer.dart';
import '../../../shared/widgets/ai_assistant_sheet.dart';
import '../../../shared/widgets/app_states.dart';
import '../../../shared/widgets/shimmer_skeletons.dart';
import '../../auth/providers/auth_provider.dart';
import '../../orders/widgets/part_order_sheet.dart';
import '../providers/inventory_provider.dart';
import '../providers/part_catalog_provider.dart';
import '../providers/vehicle_catalog_provider.dart';
import '../widgets/bulk_part_actions.dart';
import '../widgets/part_context_sheet.dart';
import '../widgets/photo_viewer_dialog.dart';
import '../widgets/vehicle_picker_field.dart';

class InventoryScreen extends ConsumerStatefulWidget {
  const InventoryScreen({super.key});

  @override
  ConsumerState<InventoryScreen> createState() => _InventoryScreenState();
}

class _InventoryScreenState extends ConsumerState<InventoryScreen> {
  final _searchCtrl = TextEditingController();
  final ScrollController _scrollController = ScrollController();
  Timer? _debounce;
  Timer? _offlineRecoveryTimer;
  final Set<int> _selectedPartIds = {};
  bool _selectionMode = false;
  bool _selectAllByQuery = false;

  List<Part> _infiniteParts = [];
  String _nextInfiniteCursor = '';
  final List<String> _cursorHistory = [];
  bool _isLoadingMore = false;
  bool _hasMoreInfinite = true;
  InventoryFilter? _lastFilter;

  @override
  void initState() {
    super.initState();
    _scrollController.addListener(_onScroll);
  }

  @override
  void dispose() {
    _scrollController.removeListener(_onScroll);
    _scrollController.dispose();
    _searchCtrl.dispose();
    _debounce?.cancel();
    _offlineRecoveryTimer?.cancel();
    super.dispose();
  }

  void _syncOfflineRecoveryTimer(bool isOffline, InventoryFilter filter) {
    if (isOffline) {
      _offlineRecoveryTimer ??= Timer.periodic(
        const Duration(seconds: 12),
        (_) {
          if (!mounted) return;
          _lastFilter = null;
          ref.invalidate(inventoryProvider(filter));
        },
      );
    } else {
      _offlineRecoveryTimer?.cancel();
      _offlineRecoveryTimer = null;
    }
  }

  void _onScroll() {
    if (!_scrollController.hasClients) return;
    final maxScroll = _scrollController.position.maxScrollExtent;
    final currentScroll = _scrollController.position.pixels;
    if (maxScroll - currentScroll <= 350) {
      _loadMoreInfinite();
    }
  }

  Future<void> _loadMoreInfinite() async {
    final filter = ref.read(inventoryFilterProvider);
    if (filter.pageSize != 'all' ||
        _isLoadingMore ||
        !_hasMoreInfinite ||
        _nextInfiniteCursor.isEmpty) {
      return;
    }
    setState(() => _isLoadingMore = true);
    try {
      final params = filter.copyWith(cursor: _nextInfiniteCursor).toQueryParameters(overrideLimit: 20);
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
      final newParts = list
          .map((e) => Part.fromJson(e as Map<String, dynamic>))
          .toList();

      if (mounted) {
        setState(() {
          _infiniteParts.addAll(newParts);
          if (_selectAllByQuery) {
            _selectedPartIds.addAll(newParts.map((p) => p.id));
          }
          final nextCursor = responseData is Map
              ? (responseData['next_cursor'] ?? responseData['nextCursor'])
                      ?.toString() ??
                  ''
              : '';
          final apiHasMore = responseData is Map &&
              (responseData['has_more'] == true ||
                  responseData['hasMore'] == true) &&
              nextCursor.isNotEmpty;
          _nextInfiniteCursor = nextCursor;
          _hasMoreInfinite = apiHasMore;
          _isLoadingMore = false;
        });
      }
    } catch (_) {
      if (mounted) {
        setState(() => _isLoadingMore = false);
      }
    }
  }

  void _onSearch(String value) {
    setState(() {});
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 400), () {
      _cursorHistory.clear();
      ref
          .read(inventoryFilterProvider.notifier)
          .update((f) => f.copyWith(search: value, cursor: ''));
    });
  }

  void _toggleSelection(Part part, [List<Part>? currentDisplayParts]) {
    HapticFeedback.selectionClick();
    setState(() {
      _selectionMode = true;
      if (_selectAllByQuery) {
        _selectAllByQuery = false;
        _selectedPartIds.clear();
        if (currentDisplayParts != null) {
          _selectedPartIds.addAll(currentDisplayParts.map((p) => p.id));
        }
        _selectedPartIds.remove(part.id);
      } else {
        if (!_selectedPartIds.add(part.id)) _selectedPartIds.remove(part.id);
      }
      if (_selectedPartIds.isEmpty && !_selectAllByQuery) {
        _selectionMode = false;
      }
    });
  }

  void _clearSelection() {
    setState(() {
      _selectionMode = false;
      _selectAllByQuery = false;
      _selectedPartIds.clear();
    });
  }

  bool _sameStringList(List<String> a, List<String> b) {
    if (a.length != b.length) return false;
    for (var i = 0; i < a.length; i++) {
      if (a[i] != b[i]) return false;
    }
    return true;
  }

  bool _samePartContent(Part a, Part b) {
    return a.id == b.id &&
        a.name == b.name &&
        a.description == b.description &&
        a.category == b.category &&
        a.price == b.price &&
        a.quantity == b.quantity &&
        a.status == b.status &&
        a.brand == b.brand &&
        a.model == b.model &&
        a.bodyBrand == b.bodyBrand &&
        a.location == b.location &&
        a.address == b.address &&
        a.salesman == b.salesman &&
        a.vin == b.vin &&
        a.carReleasePeriod == b.carReleasePeriod &&
        a.oemCode == b.oemCode &&
        a.supplierCode == b.supplierCode &&
        a.defect == b.defect &&
        a.frontRear == b.frontRear &&
        a.leftRight == b.leftRight &&
        a.topBottom == b.topBottom &&
        a.markedForDeletion == b.markedForDeletion &&
        _sameStringList(a.photos, b.photos);
  }

  bool _samePartPrefix(List<Part> currentParts, List<Part> nextParts) {
    if (currentParts.length < nextParts.length) return false;
    for (var i = 0; i < nextParts.length; i++) {
      if (!_samePartContent(currentParts[i], nextParts[i])) return false;
    }
    return true;
  }

  @override
  Widget build(BuildContext context) {
    final filter = ref.watch(inventoryFilterProvider);
    final inventoryAsync = ref.watch(inventoryProvider(filter));
    final categories =
        ref
            .watch(partCatalogProvider)
            .valueOrNull
            ?.partFormCategories
            .map((category) => category.name)
            .toList() ??
        const <String>[];
    final user = ref.watch(authProvider).valueOrNull;

    final isOffline = inventoryAsync.valueOrNull?.isOffline ?? false;
    _syncOfflineRecoveryTimer(isOffline, filter);
    final visibleParts = inventoryAsync.valueOrNull?.parts ?? const <Part>[];

    if (filter.pageSize == 'all' && inventoryAsync.hasValue) {
      final data = inventoryAsync.value!;
      if (_lastFilter != filter) {
        _lastFilter = filter;
        _infiniteParts = List.from(data.parts);
        _nextInfiniteCursor = data.nextCursor;
        _hasMoreInfinite = data.hasMore && data.nextCursor.isNotEmpty;
      } else if (!_samePartPrefix(_infiniteParts, data.parts)) {
        _infiniteParts = [
          ...data.parts,
          ..._infiniteParts.skip(data.parts.length),
        ];
        _nextInfiniteCursor = data.nextCursor;
        _hasMoreInfinite = data.hasMore && data.nextCursor.isNotEmpty;
      }
    }

    final displayParts = filter.pageSize == 'all'
        ? (_infiniteParts.isNotEmpty ? _infiniteParts : visibleParts)
        : visibleParts;

    final selectedParts = displayParts
        .where((part) => _selectedPartIds.contains(part.id))
        .toList();
    final totalCount = inventoryAsync.valueOrNull?.total ?? displayParts.length;

    return Scaffold(
      appBar: AppBar(
        leading: _selectionMode
            ? IconButton(
                tooltip: 'Отменить выбор',
                onPressed: _clearSelection,
                icon: const Icon(LucideIcons.x),
              )
            : null,
        title: Text(
          _selectionMode
              ? (_selectAllByQuery
                  ? 'Все в поиске ($totalCount)'
                  : 'Выбрано: ${_selectedPartIds.length}')
              : 'Инвентарь',
        ),
        actions: [
          if (_selectionMode) ...[
            if (!_selectAllByQuery)
              IconButton(
                tooltip: 'Выбрать все запчасти в поиске ($totalCount)',
                icon: const Icon(LucideIcons.layers),
                onPressed: () {
                  setState(() {
                    _selectAllByQuery = true;
                    _selectedPartIds.addAll(displayParts.map((p) => p.id));
                  });
                  HapticFeedback.mediumImpact();
                  ScaffoldMessenger.of(context).showSnackBar(
                    SnackBar(
                      content: Text(
                        'Выбраны все запчасти по запросу ($totalCount шт.)',
                      ),
                    ),
                  );
                },
              ),
            IconButton(
              tooltip: _selectAllByQuery
                  ? 'Оставить только на странице'
                  : (_selectedPartIds.length == displayParts.length
                      ? 'Снять выбор со всех'
                      : 'Выбрать все на странице'),
              icon: Icon(
                _selectAllByQuery
                    ? LucideIcons.list_checks
                    : (_selectedPartIds.length == displayParts.length
                        ? LucideIcons.square_x
                        : LucideIcons.check_check),
              ),
              onPressed: () {
                setState(() {
                  if (_selectAllByQuery) {
                    _selectAllByQuery = false;
                    _selectedPartIds.clear();
                    _selectedPartIds.addAll(displayParts.map((p) => p.id));
                  } else if (_selectedPartIds.length == displayParts.length) {
                    _selectedPartIds.clear();
                    _selectAllByQuery = false;
                    _selectionMode = false;
                  } else {
                    _selectedPartIds.addAll(
                      displayParts.map((part) => part.id),
                    );
                  }
                });
              },
            ),
          ],
          if (!_selectionMode) ...[
            IconButton(
              tooltip: 'Выбрать все в поиске ($totalCount)',
              icon: const Icon(LucideIcons.check_check),
              onPressed: () {
                setState(() {
                  _selectionMode = true;
                  _selectAllByQuery = true;
                  _selectedPartIds.addAll(displayParts.map((p) => p.id));
                });
                HapticFeedback.mediumImpact();
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(
                    content: Text('Выбраны все запчасти по запросу ($totalCount шт.)'),
                  ),
                );
              },
            ),
            IconButton(
              tooltip: 'Сканировать код',
              icon: const Icon(LucideIcons.qr_code),
              onPressed: () => _openScanner(context),
            ),
            IconButton(
              tooltip: 'ИИ-помощник',
              icon: const Icon(LucideIcons.bot, color: AppTheme.secondaryColor),
              onPressed: () => showModalBottomSheet<void>(
                context: context,
                isScrollControlled: true,
                builder: (_) => const AIAssistantSheet(),
              ),
            ),
            IconButton(
              tooltip: 'Профиль',
              icon: const Icon(LucideIcons.user),
              onPressed: () => _showUserMenu(context),
            ),
          ],
        ],
        bottom: _selectionMode
            ? PreferredSize(
                preferredSize: Size.fromHeight(_selectAllByQuery ? 62 : 46),
                child: _SelectionBar(
                  isAllMatching: _selectAllByQuery,
                  selectedCount: _selectedPartIds.length,
                  totalCount: totalCount,
                  displayCount: displayParts.length,
                  onSelectAllByQuery: () {
                    setState(() {
                      _selectAllByQuery = true;
                      _selectedPartIds.addAll(displayParts.map((p) => p.id));
                    });
                    HapticFeedback.mediumImpact();
                    ScaffoldMessenger.of(context).showSnackBar(
                      SnackBar(
                        content: Text(
                          'Выбраны все запчасти по запросу ($totalCount шт.)',
                        ),
                      ),
                    );
                  },
                  onSelectPage: () {
                    setState(() {
                      _selectAllByQuery = false;
                      _selectedPartIds.addAll(displayParts.map((p) => p.id));
                    });
                  },
                  onDeselectAll: () {
                    setState(() {
                      _selectAllByQuery = false;
                      _selectedPartIds.clear();
                      _selectionMode = false;
                    });
                  },
                  onSwitchToPageOnly: () {
                    setState(() {
                      _selectAllByQuery = false;
                      _selectedPartIds.clear();
                      _selectedPartIds.addAll(displayParts.map((p) => p.id));
                    });
                  },
                ),
              )
            : PreferredSize(
                preferredSize: const Size.fromHeight(68),
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(16, 4, 16, 12),
                  child: Row(
                    children: [
                      Expanded(
                        child: TextField(
                          controller: _searchCtrl,
                          onChanged: _onSearch,
                          decoration: InputDecoration(
                            hintText: 'Поиск (через запятую: фара, крыло)',
                            prefixIcon: const Icon(LucideIcons.search),
                            suffixIcon: _searchCtrl.text.isNotEmpty
                                ? IconButton(
                                    tooltip: 'Очистить поиск',
                                    icon: const Icon(LucideIcons.x),
                                    onPressed: () {
                                      _searchCtrl.clear();
                                      _onSearch('');
                                    },
                                  )
                                : null,
                            contentPadding: const EdgeInsets.symmetric(
                              vertical: 12,
                            ),
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Badge(
                        isLabelVisible: filter.activeFilterCount > 0,
                        label: Text('${filter.activeFilterCount}'),
                        child: IconButton.filledTonal(
                          tooltip: 'Фильтры',
                          onPressed: () =>
                              _showFilters(context, filter, categories),
                          icon: const Icon(LucideIcons.sliders_horizontal),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
      ),
      body: inventoryAsync.when(
        loading: () => const PartListSkeleton(),
        error: (e, _) => AppEmptyState(
          icon: LucideIcons.cloud_off,
          title: 'Не удалось загрузить склад',
          message: 'Проверьте подключение к сети и попробуйте ещё раз.',
          actionLabel: 'Повторить',
          onAction: () => ref.invalidate(inventoryProvider(filter)),
        ),
        data: (data) => Column(
          children: [
            if (data.isOffline)
              Container(
                margin: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                padding: const EdgeInsets.symmetric(
                  horizontal: 14,
                  vertical: 8,
                ),
                decoration: BoxDecoration(
                  color: AppTheme.warningColor.withValues(alpha: 0.1),
                  borderRadius: BorderRadius.circular(14),
                  border: Border.all(
                    color: AppTheme.warningColor.withValues(alpha: 0.25),
                  ),
                ),
                child: Row(
                  children: [
                    const Icon(
                      LucideIcons.cloud_off,
                      size: 18,
                      color: AppTheme.warningColor,
                    ),
                    const SizedBox(width: 10),
                    const Expanded(
                      child: Text(
                        'Оффлайн-режим · доступен только просмотр',
                        style: TextStyle(
                          color: AppTheme.warningColor,
                          fontWeight: FontWeight.w600,
                          fontSize: 13,
                        ),
                      ),
                    ),
                    TextButton.icon(
                      onPressed: () {
                        _lastFilter = null;
                        ref.invalidate(inventoryProvider(filter));
                      },
                      style: TextButton.styleFrom(
                        foregroundColor: AppTheme.warningColor,
                        padding: const EdgeInsets.symmetric(
                          horizontal: 8,
                          vertical: 4,
                        ),
                        minimumSize: Size.zero,
                        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                      ),
                      icon: const Icon(LucideIcons.refresh_cw, size: 14),
                      label: const Text(
                        'Обновить',
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            if (filter.activeFilterCount > 0) _activeFilters(filter),
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 14, 16, 6),
              child: Row(
                children: [
                  Text(
                    'Запчасти',
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                  const Spacer(),
                  PopupMenuButton<String>(
                    tooltip: 'Сколько показывать',
                    initialValue: filter.pageSize,
                    onSelected: (mode) {
                      _cursorHistory.clear();
                      ref.read(inventoryFilterProvider.notifier).update(
                            (f) => f.copyWith(pageSize: mode, cursor: ''),
                          );
                    },
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 10,
                        vertical: 5,
                      ),
                      decoration: BoxDecoration(
                        color: AppTheme.primaryColor.withValues(alpha: 0.12),
                        borderRadius: BorderRadius.circular(20),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Text(
                            filter.pageSize == 'all'
                                ? 'Все (${data.total})'
                                : '${filter.pageSize} / стр (${data.total})',
                            style: const TextStyle(
                              color: AppTheme.primaryColor,
                              fontSize: 12,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                          const SizedBox(width: 4),
                          const Icon(
                            LucideIcons.chevron_down,
                            size: 16,
                            color: AppTheme.primaryColor,
                          ),
                        ],
                      ),
                    ),
                    itemBuilder: (context) => const [
                      PopupMenuItem(
                        value: 'all',
                        child: Row(
                          children: [
                            Icon(
                              LucideIcons.infinity,
                              size: 18,
                              color: AppTheme.primaryColor,
                            ),
                            SizedBox(width: 8),
                            Text('Все (бесконечная лента)'),
                          ],
                        ),
                      ),
                      PopupMenuItem(
                        value: '20',
                        child: Text('20 на страницу'),
                      ),
                      PopupMenuItem(
                        value: '50',
                        child: Text('50 на страницу'),
                      ),
                      PopupMenuItem(
                        value: '100',
                        child: Text('100 на страницу'),
                      ),
                    ],
                  ),
                ],
              ),
            ),
            Expanded(
              child: displayParts.isEmpty
                  ? const AppEmptyState(
                      icon: LucideIcons.search_x,
                      title: 'Ничего не найдено',
                      message:
                          'Попробуйте изменить запрос или очистить строку поиска.',
                    )
                  : RefreshIndicator(
                      onRefresh: () async {
                        _lastFilter = null;
                        return ref.invalidate(inventoryProvider(filter));
                      },
                      child: ListView.builder(
                        controller: _scrollController,
                        padding: const EdgeInsets.fromLTRB(16, 6, 16, 16),
                        itemCount: displayParts.length +
                            (filter.pageSize == 'all' && _isLoadingMore ? 1 : 0),
                        itemBuilder: (ctx, i) {
                          if (i >= displayParts.length) {
                            return const Padding(
                              padding: EdgeInsets.symmetric(vertical: 16),
                              child: Center(
                                child: SizedBox(
                                  width: 24,
                                  height: 24,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2.5,
                                  ),
                                ),
                              ),
                            );
                          }
                          return Padding(
                            padding: const EdgeInsets.only(bottom: 10),
                            child: _PartCard(
                              part: displayParts[i],
                              selected: _selectAllByQuery ||
                                  _selectedPartIds.contains(
                                    displayParts[i].id,
                                  ),
                              selectionMode: _selectionMode,
                              onTap: () {
                                if (_selectionMode) {
                                  _toggleSelection(displayParts[i], displayParts);
                                } else {
                                  context.go(
                                    '/inventory/part/${displayParts[i].id}',
                                  );
                                }
                              },
                              onLongPress: () =>
                                  _toggleSelection(displayParts[i], displayParts),
                            ),
                          );
                        },
                      ),
                    ),
            ),
            // Пагинация
            if (filter.pageSize != 'all' &&
                (_cursorHistory.isNotEmpty ||
                    (data.hasMore && data.nextCursor.isNotEmpty)) &&
                !_selectionMode)
              _Pagination(
                current: _cursorHistory.length + 1,
                total: (data.total / (int.tryParse(filter.pageSize) ?? 20))
                    .ceil()
                    .clamp(1, 999999),
                canPrev: _cursorHistory.isNotEmpty,
                canNext: data.hasMore && data.nextCursor.isNotEmpty,
                onPrev: () {
                  if (_cursorHistory.isEmpty) return;
                  final prevCursor = _cursorHistory.removeLast();
                  ref
                      .read(inventoryFilterProvider.notifier)
                      .update((f) => f.copyWith(cursor: prevCursor));
                },
                onNext: () {
                  if (!data.hasMore || data.nextCursor.isEmpty) return;
                  setState(() => _cursorHistory.add(filter.cursor));
                  ref
                      .read(inventoryFilterProvider.notifier)
                      .update((f) => f.copyWith(cursor: data.nextCursor));
                },
              ),
          ],
        ),
      ),
      floatingActionButton: !_selectionMode && (user?.isOperator == true)
          ? FloatingActionButton.extended(
              onPressed: isOffline
                  ? () => ScaffoldMessenger.of(context).showSnackBar(
                        const SnackBar(
                          content: Text(
                            'В оффлайн-режиме добавление недоступно',
                          ),
                        ),
                      )
                  : () => _showAddMenu(context),
              icon: const Icon(LucideIcons.plus),
              label: const Text('Добавить'),
            )
          : null,
      bottomNavigationBar: _selectionMode
          ? _BulkActionBar(
              count: _selectedPartIds.length,
              totalCount: totalCount,
              isAllMatching: _selectAllByQuery,
              enabled: !isOffline && (_selectAllByQuery || selectedParts.isNotEmpty),
              onOrder: () async {
                if (_selectAllByQuery) {
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(
                      content: Text(
                        'Оформление заказа доступно только для конкретных выбранных запчастей на экране',
                      ),
                    ),
                  );
                  return;
                }
                if (selectedParts.any((part) => part.quantity <= 0)) {
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(
                      content: Text(
                        'Для заказа выберите только запчасти в наличии',
                      ),
                    ),
                  );
                  return;
                }
                final created = await showPartsOrderSheet(
                  context,
                  ref,
                  selectedParts,
                );
                if (!context.mounted) return;
                if (created) {
                  _clearSelection();
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(content: Text('Заказ оформлен')),
                  );
                }
              },
              onEdit: () async {
                final changed = await showBulkEditSheet(
                  context,
                  ref,
                  parts: selectedParts,
                  categories: categories,
                  activeFilter: filter,
                  initialSelectAllByQuery: _selectAllByQuery,
                  totalMatchingCount: totalCount,
                );
                if (!context.mounted) return;
                if (changed) {
                  _clearSelection();
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(content: Text('Запчасти обновлены')),
                  );
                }
              },
              onDelete: () async {
                final deleted = await confirmBulkDelete(
                  context,
                  ref,
                  parts: selectedParts,
                  selectAllByQuery: _selectAllByQuery,
                  activeFilter: filter,
                  totalMatchingCount: totalCount,
                );
                if (!context.mounted) return;
                if (deleted) {
                  _clearSelection();
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(content: Text('Запчасти удалены')),
                  );
                }
              },
            )
          : null,
    );
  }

  Future<void> _showFilters(
    BuildContext context,
    InventoryFilter current,
    List<String> categories,
  ) async {
    final result = await showModalBottomSheet<InventoryFilter>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (_) => FractionallySizedBox(
        heightFactor: 0.92,
        child: _InventoryFilterSheet(current: current, categories: categories),
      ),
    );
    if (result != null && mounted) {
      _cursorHistory.clear();
      ref.read(inventoryFilterProvider.notifier).state = result;
    }
  }

  Widget _activeFilters(InventoryFilter filter) {
    final chips = <Widget>[];

    void addChip(String label, InventoryFilter cleared) {
      chips.add(
        InputChip(
          label: Text(label),
          visualDensity: VisualDensity.compact,
          onDeleted: () {
            _cursorHistory.clear();
            ref.read(inventoryFilterProvider.notifier).state = cleared;
          },
        ),
      );
    }

    if (filter.category.isNotEmpty) {
      addChip(
        'Категория: ${filter.category}',
        filter.copyWith(category: '', cursor: ''),
      );
    }
    if (filter.brand.isNotEmpty) {
      addChip('Бренд: ${filter.brand}', filter.copyWith(brand: '', cursor: ''));
    }
    if (filter.model.isNotEmpty) {
      addChip('Модель: ${filter.model}', filter.copyWith(model: '', cursor: ''));
    }
    if (filter.location.isNotEmpty) {
      addChip(
        'Место: ${filter.location}',
        filter.copyWith(location: '', cursor: ''),
      );
    }
    if (filter.salesman.isNotEmpty) {
      addChip(
        'Продавец: ${filter.salesman}',
        filter.copyWith(salesman: '', cursor: ''),
      );
    }
    if (filter.status.isNotEmpty) {
      addChip(
        filter.status == 'true' ? 'Доступно' : 'Недоступно',
        filter.copyWith(status: '', cursor: ''),
      );
    }
    if (filter.hasPhoto != 'all') {
      addChip(
        filter.hasPhoto == 'with' ? 'С фото' : 'Без фото',
        filter.copyWith(hasPhoto: 'all', cursor: ''),
      );
    }
    if (filter.pageSize != 'all') {
      addChip(
        'Показывать: ${filter.pageSize} / стр',
        filter.copyWith(pageSize: 'all', cursor: ''),
      );
    }
    if (filter.number.isNotEmpty) {
      addChip('Номер: ${filter.number}', filter.copyWith(number: '', cursor: ''));
    }
    if (filter.oemCode.isNotEmpty) {
      addChip('OEM: ${filter.oemCode}', filter.copyWith(oemCode: '', cursor: ''));
    }
    if (filter.vin.isNotEmpty) {
      addChip('VIN: ${filter.vin}', filter.copyWith(vin: '', cursor: ''));
    }
    if (filter.carReleasePeriod.isNotEmpty) {
      addChip('Период: ${filter.carReleasePeriod}', filter.copyWith(carReleasePeriod: '', cursor: ''));
    }
    if (filter.bodyBrand.isNotEmpty) {
      addChip('Кузов: ${filter.bodyBrand}', filter.copyWith(bodyBrand: '', cursor: ''));
    }
    if (filter.engineBrand.isNotEmpty) {
      addChip('Двигатель: ${filter.engineBrand}', filter.copyWith(engineBrand: '', cursor: ''));
    }
    if (filter.carReleaseDate.isNotEmpty) {
      addChip('Год: ${filter.carReleaseDate}', filter.copyWith(carReleaseDate: '', cursor: ''));
    }
    if (filter.transmission.isNotEmpty) {
      addChip('КПП: ${filter.transmission}', filter.copyWith(transmission: '', cursor: ''));
    }
    if (filter.drive.isNotEmpty) {
      addChip('Привод: ${filter.drive}', filter.copyWith(drive: '', cursor: ''));
    }
    if (filter.condition.isNotEmpty) {
      addChip('Состояние: ${filter.condition}', filter.copyWith(condition: '', cursor: ''));
    }
    if (filter.manufacturer.isNotEmpty) {
      addChip('Производитель: ${filter.manufacturer}', filter.copyWith(manufacturer: '', cursor: ''));
    }
    if (filter.defect.isNotEmpty) {
      addChip('Дефект: ${filter.defect}', filter.copyWith(defect: '', cursor: ''));
    }
    if (filter.color.isNotEmpty) {
      addChip('Цвет: ${filter.color}', filter.copyWith(color: '', cursor: ''));
    }
    if (filter.address.isNotEmpty) {
      addChip('Адрес: ${filter.address}', filter.copyWith(address: '', cursor: ''));
    }
    if (filter.minPrice.isNotEmpty) {
      addChip('Цена от: ${filter.minPrice} ₽', filter.copyWith(minPrice: '', cursor: ''));
    }
    if (filter.maxPrice.isNotEmpty) {
      addChip('Цена до: ${filter.maxPrice} ₽', filter.copyWith(maxPrice: '', cursor: ''));
    }
    if (filter.minQuantity.isNotEmpty) {
      addChip('Кол-во от: ${filter.minQuantity}', filter.copyWith(minQuantity: '', cursor: ''));
    }
    if (filter.maxQuantity.isNotEmpty) {
      addChip('Кол-во до: ${filter.maxQuantity}', filter.copyWith(maxQuantity: '', cursor: ''));
    }
    if (filter.frontRear.isNotEmpty) {
      final label = filter.frontRear == 'F'
          ? 'F (Перед)'
          : (filter.frontRear == 'R' ? 'R (Зад)' : filter.frontRear);
      addChip('Перед/зад: $label', filter.copyWith(frontRear: '', cursor: ''));
    }
    if (filter.leftRight.isNotEmpty) {
      final label = filter.leftRight == 'L'
          ? 'L (Лево)'
          : (filter.leftRight == 'R' ? 'R (Право)' : filter.leftRight);
      addChip('Право/лево: $label', filter.copyWith(leftRight: '', cursor: ''));
    }
    if (filter.topBottom.isNotEmpty) {
      addChip('Верх/низ: ${filter.topBottom}', filter.copyWith(topBottom: '', cursor: ''));
    }
    if (filter.manufacturerCode.isNotEmpty) {
      addChip('Код произв.: ${filter.manufacturerCode}', filter.copyWith(manufacturerCode: '', cursor: ''));
    }
    if (filter.supplierCode.isNotEmpty) {
      addChip('Код поставки: ${filter.supplierCode}', filter.copyWith(supplierCode: '', cursor: ''));
    }
    if (filter.transmissionModel.isNotEmpty) {
      addChip('Модель КПП: ${filter.transmissionModel}', filter.copyWith(transmissionModel: '', cursor: ''));
    }
    if (filter.wearPercentage.isNotEmpty) {
      addChip('Износ: ${filter.wearPercentage}', filter.copyWith(wearPercentage: '', cursor: ''));
    }
    if (filter.season.isNotEmpty) {
      addChip('Сезон: ${filter.season}', filter.copyWith(season: '', cursor: ''));
    }
    if (filter.diameter.isNotEmpty) {
      addChip('Диаметр: ${filter.diameter}', filter.copyWith(diameter: '', cursor: ''));
    }
    if (filter.width.isNotEmpty) {
      addChip('Ширина: ${filter.width}', filter.copyWith(width: '', cursor: ''));
    }
    if (filter.profile.isNotEmpty) {
      addChip('Профиль: ${filter.profile}', filter.copyWith(profile: '', cursor: ''));
    }
    if (filter.tireQuantity.isNotEmpty) {
      addChip('Кол-во шин: ${filter.tireQuantity}', filter.copyWith(tireQuantity: '', cursor: ''));
    }
    if (filter.drilling.isNotEmpty) {
      addChip('Сверловка: ${filter.drilling}', filter.copyWith(drilling: '', cursor: ''));
    }
    if (filter.offset.isNotEmpty) {
      addChip('Вылет: ${filter.offset}', filter.copyWith(offset: '', cursor: ''));
    }
    if (filter.centerHoleDiameter.isNotEmpty) {
      addChip('Диаметр ЦО: ${filter.centerHoleDiameter}', filter.copyWith(centerHoleDiameter: '', cursor: ''));
    }
    if (filter.tireModel.isNotEmpty) {
      addChip('Модель шины: ${filter.tireModel}', filter.copyWith(tireModel: '', cursor: ''));
    }

    return SizedBox(
      height: 46,
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
        itemCount: chips.length,
        separatorBuilder: (_, _) => const SizedBox(width: 6),
        itemBuilder: (_, index) => chips[index],
      ),
    );
  }

  void _showAddMenu(BuildContext context) {
    showModalBottomSheet(
      context: context,
      builder: (_) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              leading: const Icon(
                LucideIcons.car,
                color: AppTheme.primaryColor,
              ),
              title: const Text('Добавить одну запчасть'),
              onTap: () {
                Navigator.pop(context);
                context.go('/inventory/add');
              },
            ),
            ListTile(
              leading: const Icon(
                LucideIcons.receipt,
                color: AppTheme.primaryColor,
              ),
              title: const Text('Создать дефектную ведомость'),
              onTap: () {
                Navigator.pop(context);
                context.go('/inventory/defect-report');
              },
            ),
          ],
        ),
      ),
    );
  }

  void _showUserMenu(BuildContext context) {
    final user = ref.read(authProvider).valueOrNull;
    showModalBottomSheet(
      context: context,
      builder: (_) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (user?.isAdmin == true)
              ListTile(
                leading: const Icon(LucideIcons.shield_check),
                title: const Text('Администрирование'),
                onTap: () {
                  Navigator.pop(context);
                  context.push('/admin');
                },
              ),
            ListTile(
              leading: const Icon(LucideIcons.log_out),
              title: const Text('Выйти'),
              onTap: () {
                Navigator.pop(context);
                ref.read(authProvider.notifier).logout();
              },
            ),
          ],
        ),
      ),
    );
  }

  void _openScanner(BuildContext context) {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.black,
      builder: (ctx) => FractionallySizedBox(
        heightFactor: 0.85,
        child: _ScannerModal(
          onScan: (code) {
            Navigator.pop(ctx);
            _handleScanResult(code);
          },
        ),
      ),
    );
  }

  void _handleScanResult(String code) {
    if (code.startsWith('ap:')) {
      final parts = code.split(':');
      if (parts.length >= 4) {
        final idStr = parts[1];
        final tsStr = parts[2];
        final hmacStr = parts[3];

        final id = int.tryParse(idStr);
        final ts = int.tryParse(tsStr);

        if (id != null && ts != null) {
          final isValid = QrSigner.verify(id, ts, hmacStr);
          if (isValid) {
            context.go('/inventory/part/$id');
            return;
          } else {
            ScaffoldMessenger.of(context).showSnackBar(
              const SnackBar(
                content: Text('Неверная подпись QR-кода запчасти'),
                backgroundColor: Colors.red,
              ),
            );
            return;
          }
        }
      }
    }
    _searchCtrl.text = code;
    _onSearch(code);
  }
}

const _defaultPartCategories = [
  'Выхлопная система',
  'Двигатель',
  'Диски и шины',
  'Кузов',
  'Кузов внутри',
  'Кузов снаружи',
  'Оптика',
  'Пневмосистема',
  'Подвеска',
  'Подвеска ДВС/КПП',
  'Подвеска задних колес',
  'Подвеска передних колес',
  'Рулевое управление',
  'Система кондиционирования',
  'Система охлаждения и отопления',
  'Система выхлопа (Глушитель)',
  'Система рулевого управления',
  'Система фильтрации (Фильтры)',
  'Сопутствующие товары',
  'Стекла',
  'Тормоза',
  'Тормозная система',
  'Трансмиссия',
  'Шины и диски',
  'Электрика',
  'Электрооснащение',
  'Автохимия и масла',
  'Аксессуары и тюннинг',
  'Интерьер',
  'Другое',
];

class _InventoryFilterSheet extends ConsumerStatefulWidget {
  final InventoryFilter current;
  final List<String> categories;

  const _InventoryFilterSheet({
    required this.current,
    required this.categories,
  });

  @override
  ConsumerState<_InventoryFilterSheet> createState() => _InventoryFilterSheetState();
}

class _InventoryFilterSheetState extends ConsumerState<_InventoryFilterSheet> {
  late final TextEditingController _brandController;
  late final TextEditingController _modelController;
  late final TextEditingController _locationController;
  late final TextEditingController _addressController;
  late final TextEditingController _salesmanController;
  late final TextEditingController _numberController;
  late final TextEditingController _oemCodeController;
  late final TextEditingController _vinController;
  late final TextEditingController _carReleasePeriodController;
  late final TextEditingController _bodyBrandController;
  late final TextEditingController _engineBrandController;
  late final TextEditingController _carReleaseDateController;
  late final TextEditingController _manufacturerController;
  late final TextEditingController _defectController;
  late final TextEditingController _colorController;
  late final TextEditingController _minPriceController;
  late final TextEditingController _maxPriceController;
  late final TextEditingController _minQuantityController;
  late final TextEditingController _maxQuantityController;
  late final TextEditingController _manufacturerCodeController;
  late final TextEditingController _supplierCodeController;
  late final TextEditingController _transmissionModelController;
  late final TextEditingController _wearPercentageController;
  late final TextEditingController _diameterController;
  late final TextEditingController _widthController;
  late final TextEditingController _profileController;
  late final TextEditingController _tireQuantityController;
  late final TextEditingController _drillingController;
  late final TextEditingController _offsetController;
  late final TextEditingController _centerHoleDiameterController;
  late final TextEditingController _tireModelController;
  late String _category;
  late String _transmission;
  late String _drive;
  late String _frontRear;
  late String _leftRight;
  late String _topBottom;
  late String _condition;
  late String _season;
  late String _status;
  late String _hasPhoto;
  late String _pageSize;

  @override
  void initState() {
    super.initState();
    _brandController = TextEditingController(text: widget.current.brand);
    _modelController = TextEditingController(text: widget.current.model);
    _locationController = TextEditingController(text: widget.current.location);
    _addressController = TextEditingController(text: widget.current.address);
    _salesmanController = TextEditingController(text: widget.current.salesman);
    _numberController = TextEditingController(text: widget.current.number);
    _oemCodeController = TextEditingController(text: widget.current.oemCode);
    _vinController = TextEditingController(text: widget.current.vin);
    _carReleasePeriodController = TextEditingController(text: widget.current.carReleasePeriod);
    _bodyBrandController = TextEditingController(text: widget.current.bodyBrand);
    _engineBrandController = TextEditingController(text: widget.current.engineBrand);
    _carReleaseDateController = TextEditingController(text: widget.current.carReleaseDate);
    _manufacturerController = TextEditingController(text: widget.current.manufacturer);
    _defectController = TextEditingController(text: widget.current.defect);
    _colorController = TextEditingController(text: widget.current.color);
    _minPriceController = TextEditingController(text: widget.current.minPrice);
    _maxPriceController = TextEditingController(text: widget.current.maxPrice);
    _minQuantityController = TextEditingController(text: widget.current.minQuantity);
    _maxQuantityController = TextEditingController(text: widget.current.maxQuantity);
    _manufacturerCodeController = TextEditingController(text: widget.current.manufacturerCode);
    _supplierCodeController = TextEditingController(text: widget.current.supplierCode);
    _transmissionModelController = TextEditingController(text: widget.current.transmissionModel);
    _wearPercentageController = TextEditingController(text: widget.current.wearPercentage);
    _diameterController = TextEditingController(text: widget.current.diameter);
    _widthController = TextEditingController(text: widget.current.width);
    _profileController = TextEditingController(text: widget.current.profile);
    _tireQuantityController = TextEditingController(text: widget.current.tireQuantity);
    _drillingController = TextEditingController(text: widget.current.drilling);
    _offsetController = TextEditingController(text: widget.current.offset);
    _centerHoleDiameterController = TextEditingController(text: widget.current.centerHoleDiameter);
    _tireModelController = TextEditingController(text: widget.current.tireModel);
    _category = widget.current.category;
    _transmission = widget.current.transmission;
    _drive = widget.current.drive;

    _frontRear = widget.current.frontRear;
    if (_frontRear.toLowerCase() == 'перед') _frontRear = 'F';
    if (_frontRear.toLowerCase() == 'зад') _frontRear = 'R';

    _leftRight = widget.current.leftRight;
    if (_leftRight.toLowerCase() == 'лево') _leftRight = 'L';
    if (_leftRight.toLowerCase() == 'право') _leftRight = 'R';

    _topBottom = widget.current.topBottom;
    if (_topBottom.toLowerCase() == 'верх') _topBottom = 'Верх';
    if (_topBottom.toLowerCase() == 'низ') _topBottom = 'Низ';
    if (_topBottom.toLowerCase() == 'середина') _topBottom = 'Середина';

    _condition = widget.current.condition;
    final condLower = _condition.toLowerCase();
    if (condLower == 'б/у' || condLower == 'бу') {
      _condition = 'Б/У';
    } else if (condLower == 'новое' || condLower == 'новый' || condLower == 'новая') {
      _condition = 'Новое';
    }

    _season = widget.current.season;
    final seasonLower = _season.toLowerCase();
    if (seasonLower.contains('всесез')) {
      _season = 'Всесезонные';
    } else if (seasonLower.contains('зим')) {
      _season = 'Зимние';
    } else if (seasonLower.contains('лет')) {
      _season = 'Летние';
    }
    _status = widget.current.status;
    _hasPhoto = widget.current.hasPhoto;
    _pageSize = widget.current.pageSize;
  }

  @override
  void dispose() {
    _brandController.dispose();
    _modelController.dispose();
    _locationController.dispose();
    _addressController.dispose();
    _salesmanController.dispose();
    _numberController.dispose();
    _oemCodeController.dispose();
    _vinController.dispose();
    _carReleasePeriodController.dispose();
    _bodyBrandController.dispose();
    _engineBrandController.dispose();
    _carReleaseDateController.dispose();
    _manufacturerController.dispose();
    _defectController.dispose();
    _colorController.dispose();
    _minPriceController.dispose();
    _maxPriceController.dispose();
    _minQuantityController.dispose();
    _maxQuantityController.dispose();
    _manufacturerCodeController.dispose();
    _supplierCodeController.dispose();
    _transmissionModelController.dispose();
    _wearPercentageController.dispose();
    _diameterController.dispose();
    _widthController.dispose();
    _profileController.dispose();
    _tireQuantityController.dispose();
    _drillingController.dispose();
    _offsetController.dispose();
    _centerHoleDiameterController.dispose();
    _tireModelController.dispose();
    super.dispose();
  }

  void _reset() {
    setState(() {
      _brandController.clear();
      _modelController.clear();
      _locationController.clear();
      _addressController.clear();
      _salesmanController.clear();
      _numberController.clear();
      _oemCodeController.clear();
      _vinController.clear();
      _carReleasePeriodController.clear();
      _bodyBrandController.clear();
      _engineBrandController.clear();
      _carReleaseDateController.clear();
      _manufacturerController.clear();
      _defectController.clear();
      _colorController.clear();
      _minPriceController.clear();
      _maxPriceController.clear();
      _minQuantityController.clear();
      _maxQuantityController.clear();
      _manufacturerCodeController.clear();
      _supplierCodeController.clear();
      _transmissionModelController.clear();
      _wearPercentageController.clear();
      _diameterController.clear();
      _widthController.clear();
      _profileController.clear();
      _tireQuantityController.clear();
      _drillingController.clear();
      _offsetController.clear();
      _centerHoleDiameterController.clear();
      _tireModelController.clear();
      _category = '';
      _transmission = '';
      _drive = '';
      _frontRear = '';
      _leftRight = '';
      _topBottom = '';
      _condition = '';
      _season = '';
      _status = '';
      _hasPhoto = 'with';
      _pageSize = 'all';
    });
  }

  void _apply() {
    Navigator.pop(
      context,
      widget.current.copyWith(
        category: _category,
        brand: _brandController.text.trim(),
        model: _modelController.text.trim(),
        location: _locationController.text.trim(),
        address: _addressController.text.trim(),
        salesman: _salesmanController.text.trim(),
        number: _numberController.text.trim(),
        oemCode: _oemCodeController.text.trim(),
        vin: _vinController.text.trim(),
        carReleasePeriod: _carReleasePeriodController.text.trim(),
        bodyBrand: _bodyBrandController.text.trim(),
        engineBrand: _engineBrandController.text.trim(),
        carReleaseDate: _carReleaseDateController.text.trim(),
        transmission: _transmission,
        drive: _drive,
        condition: _condition,
        manufacturer: _manufacturerController.text.trim(),
        defect: _defectController.text.trim(),
        color: _colorController.text.trim(),
        minPrice: _minPriceController.text.trim(),
        maxPrice: _maxPriceController.text.trim(),
        minQuantity: _minQuantityController.text.trim(),
        maxQuantity: _maxQuantityController.text.trim(),
        frontRear: _frontRear,
        leftRight: _leftRight,
        topBottom: _topBottom,
        manufacturerCode: _manufacturerCodeController.text.trim(),
        supplierCode: _supplierCodeController.text.trim(),
        transmissionModel: _transmissionModelController.text.trim(),
        wearPercentage: _wearPercentageController.text.trim(),
        season: _season,
        diameter: _diameterController.text.trim(),
        width: _widthController.text.trim(),
        profile: _profileController.text.trim(),
        tireQuantity: _tireQuantityController.text.trim(),
        drilling: _drillingController.text.trim(),
        offset: _offsetController.text.trim(),
        centerHoleDiameter: _centerHoleDiameterController.text.trim(),
        tireModel: _tireModelController.text.trim(),
        status: _status,
        hasPhoto: _hasPhoto,
        pageSize: _pageSize,
        cursor: '',
      ),
    );
  }

  int get _mainFiltersCount {
    var count = 0;
    if (_brandController.text.trim().isNotEmpty) count++;
    if (_modelController.text.trim().isNotEmpty) count++;
    if (_category.isNotEmpty) count++;
    if (_carReleaseDateController.text.trim().isNotEmpty) count++;
    if (_condition.isNotEmpty) count++;
    if (_minPriceController.text.trim().isNotEmpty || _maxPriceController.text.trim().isNotEmpty) count++;
    if (_minQuantityController.text.trim().isNotEmpty || _maxQuantityController.text.trim().isNotEmpty) count++;
    if (_status.isNotEmpty) count++;
    if (_hasPhoto != 'with') count++;
    if (_pageSize != 'all') count++;
    return count;
  }

  int get _bodyEngineFiltersCount {
    var count = 0;
    if (_bodyBrandController.text.trim().isNotEmpty) count++;
    if (_engineBrandController.text.trim().isNotEmpty) count++;
    if (_vinController.text.trim().isNotEmpty) count++;
    if (_carReleasePeriodController.text.trim().isNotEmpty) count++;
    if (_numberController.text.trim().isNotEmpty) count++;
    if (_oemCodeController.text.trim().isNotEmpty) count++;
    if (_defectController.text.trim().isNotEmpty) count++;
    if (_colorController.text.trim().isNotEmpty) count++;
    return count;
  }

  int get _transmissionFiltersCount {
    var count = 0;
    if (_transmission.isNotEmpty) count++;
    if (_transmissionModelController.text.trim().isNotEmpty) count++;
    if (_drive.isNotEmpty) count++;
    if (_frontRear.isNotEmpty) count++;
    if (_leftRight.isNotEmpty) count++;
    if (_topBottom.isNotEmpty) count++;
    return count;
  }

  int get _warehouseFiltersCount {
    var count = 0;
    if (_locationController.text.trim().isNotEmpty) count++;
    if (_addressController.text.trim().isNotEmpty) count++;
    if (_salesmanController.text.trim().isNotEmpty) count++;
    if (_manufacturerController.text.trim().isNotEmpty) count++;
    if (_manufacturerCodeController.text.trim().isNotEmpty) count++;
    if (_supplierCodeController.text.trim().isNotEmpty) count++;
    if (_wearPercentageController.text.trim().isNotEmpty) count++;
    return count;
  }

  int get _wheelsFiltersCount {
    var count = 0;
    if (_season.isNotEmpty) count++;
    if (_diameterController.text.trim().isNotEmpty) count++;
    if (_widthController.text.trim().isNotEmpty) count++;
    if (_profileController.text.trim().isNotEmpty) count++;
    if (_tireQuantityController.text.trim().isNotEmpty) count++;
    if (_drillingController.text.trim().isNotEmpty) count++;
    if (_offsetController.text.trim().isNotEmpty) count++;
    if (_centerHoleDiameterController.text.trim().isNotEmpty) count++;
    if (_tireModelController.text.trim().isNotEmpty) count++;
    return count;
  }

  int get _totalFiltersCount =>
      _mainFiltersCount +
      _bodyEngineFiltersCount +
      _transmissionFiltersCount +
      _warehouseFiltersCount +
      _wheelsFiltersCount;

  Widget _buildTab(String label, IconData icon, int count) {
    return Tab(
      height: 44,
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 16),
          const SizedBox(width: 6),
          Text(label),
          if (count > 0) ...[
            const SizedBox(width: 6),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
              decoration: BoxDecoration(
                color: AppTheme.primaryColor,
                borderRadius: BorderRadius.circular(10),
              ),
              child: Text(
                '$count',
                style: const TextStyle(
                  color: Colors.white,
                  fontSize: 11,
                  fontWeight: FontWeight.bold,
                  height: 1.1,
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final vehicleCatalog = ref.watch(vehicleCatalogProvider).valueOrNull;
    final partCatalog = ref.watch(partCatalogProvider).valueOrNull;

    final brandOptions = vehicleCatalog?.brands.map((b) => b.name).toList() ?? const <String>[];
    final modelOptions = vehicleCatalog?.modelsOf(_brandController.text.trim()) ?? const <String>[];
    final bodyOptions = vehicleCatalog?.bodiesOf(_brandController.text.trim(), _modelController.text.trim()) ?? const <String>[];
    final engineOptions = vehicleCatalog?.enginesOf(_brandController.text.trim(), _modelController.text.trim()) ?? const <String>[];

    final transmissionCatalogOptions = partCatalog?.optionsForAttribute('transmission') ?? const <String>[];
    final driveCatalogOptions = partCatalog?.optionsForAttribute('drive') ?? const <String>[];

    final categories = {
      ..._defaultPartCategories,
      ...widget.categories.where((category) => category.isNotEmpty),
      if (_category.isNotEmpty) _category,
    }.toList()..sort();
    final keyboardInset = MediaQuery.viewInsetsOf(context).bottom;
    final shelvesAsync = ref.watch(shelvesProvider);
    final shelves = shelvesAsync.valueOrNull ?? const <String>[];

    return DefaultTabController(
      length: 5,
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 8, 8, 4),
            child: Row(
              children: [
                Expanded(
                  child: Row(
                    children: [
                      Text(
                        'Фильтры запчастей',
                        style: Theme.of(context).textTheme.titleLarge,
                      ),
                      if (_totalFiltersCount > 0) ...[
                        const SizedBox(width: 8),
                        Container(
                          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                          decoration: BoxDecoration(
                            color: AppTheme.primaryColor.withValues(alpha: 0.18),
                            borderRadius: BorderRadius.circular(12),
                            border: Border.all(
                              color: AppTheme.primaryColor.withValues(alpha: 0.5),
                              width: 1,
                            ),
                          ),
                          child: Text(
                            '$_totalFiltersCount',
                            style: const TextStyle(
                              color: AppTheme.primaryColor,
                              fontSize: 12,
                              fontWeight: FontWeight.bold,
                            ),
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
                IconButton(
                  tooltip: 'Закрыть',
                  onPressed: () => Navigator.pop(context),
                  icon: const Icon(LucideIcons.x),
                ),
              ],
            ),
          ),
          TabBar(
            isScrollable: true,
            tabAlignment: TabAlignment.start,
            dividerColor: Theme.of(context).dividerColor.withValues(alpha: 0.25),
            tabs: [
              _buildTab('Основные', LucideIcons.sliders_horizontal, _mainFiltersCount),
              _buildTab('Кузов и ДВС', LucideIcons.wrench, _bodyEngineFiltersCount),
              _buildTab('КПП и привод', LucideIcons.git_fork, _transmissionFiltersCount),
              _buildTab('Склад', LucideIcons.boxes, _warehouseFiltersCount),
              _buildTab('Шины и диски', LucideIcons.disc, _wheelsFiltersCount),
            ],
          ),
          Expanded(
            child: TabBarView(
              children: [
                // 1. Основные
                ListView(
                  padding: EdgeInsets.fromLTRB(20, 16, 20, keyboardInset + 20),
                  children: [
                    DropdownButtonFormField<String>(
                      key: ValueKey('category-$_category'),
                      initialValue: _category,
                      isExpanded: true,
                      decoration: const InputDecoration(labelText: 'Категория'),
                      items: [
                        const DropdownMenuItem(
                          value: '',
                          child: Text('Все категории'),
                        ),
                        ...categories.map(
                          (category) => DropdownMenuItem(
                            value: category,
                            child: Text(category, overflow: TextOverflow.ellipsis),
                          ),
                        ),
                      ],
                      onChanged: (value) => setState(() => _category = value ?? ''),
                    ),
                    VehiclePickerField(
                      controller: _brandController,
                      label: 'Бренд',
                      options: brandOptions,
                      onSelected: (_) => setState(() {}),
                    ),
                    VehiclePickerField(
                      controller: _modelController,
                      label: 'Модель',
                      options: modelOptions,
                      hint: _brandController.text.trim().isEmpty ? 'Сначала выберите бренд' : null,
                      onSelected: (_) => setState(() {}),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _carReleaseDateController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Год выпуска',
                        hintText: '2015…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    DropdownButtonFormField<String>(
                      key: ValueKey('condition-$_condition'),
                      initialValue: _condition,
                      isExpanded: true,
                      decoration: const InputDecoration(labelText: 'Состояние'),
                      items: [
                        const DropdownMenuItem(value: '', child: Text('Все состояния')),
                        const DropdownMenuItem(value: 'Б/У', child: Text('Б/У')),
                        const DropdownMenuItem(value: 'Новое', child: Text('Новое')),
                        if (_condition.isNotEmpty && _condition != 'Б/У' && _condition != 'Новое')
                          DropdownMenuItem(value: _condition, child: Text(_condition)),
                      ],
                      onChanged: (value) => setState(() => _condition = value ?? ''),
                    ),
                    const SizedBox(height: 12),
                    Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: _minPriceController,
                            keyboardType: TextInputType.number,
                            onChanged: (_) => setState(() {}),
                            decoration: const InputDecoration(
                              labelText: 'Цена от (₽)',
                              hintText: '0',
                            ),
                          ),
                        ),
                        const SizedBox(width: 12),
                        Expanded(
                          child: TextField(
                            controller: _maxPriceController,
                            keyboardType: TextInputType.number,
                            onChanged: (_) => setState(() {}),
                            decoration: const InputDecoration(
                              labelText: 'Цена до (₽)',
                              hintText: '100000',
                            ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 12),
                    Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: _minQuantityController,
                            keyboardType: TextInputType.number,
                            onChanged: (_) => setState(() {}),
                            decoration: const InputDecoration(
                              labelText: 'Кол-во от',
                              hintText: '1',
                            ),
                          ),
                        ),
                        const SizedBox(width: 12),
                        Expanded(
                          child: TextField(
                            controller: _maxQuantityController,
                            keyboardType: TextInputType.number,
                            onChanged: (_) => setState(() {}),
                            decoration: const InputDecoration(
                              labelText: 'Кол-во до',
                              hintText: '100',
                            ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 12),
                    DropdownButtonFormField<String>(
                      key: ValueKey('status-$_status'),
                      initialValue: _status,
                      decoration: const InputDecoration(labelText: 'Статус'),
                      items: const [
                        DropdownMenuItem(value: '', child: Text('Все статусы')),
                        DropdownMenuItem(value: 'true', child: Text('Доступно')),
                        DropdownMenuItem(value: 'false', child: Text('Недоступно')),
                      ],
                      onChanged: (value) => setState(() => _status = value ?? ''),
                    ),
                    const SizedBox(height: 12),
                    DropdownButtonFormField<String>(
                      key: ValueKey('photo-$_hasPhoto'),
                      initialValue: _hasPhoto,
                      decoration: const InputDecoration(labelText: 'Фото'),
                      items: const [
                        DropdownMenuItem(value: 'all', child: Text('Все')),
                        DropdownMenuItem(value: 'with', child: Text('С фото')),
                        DropdownMenuItem(value: 'without', child: Text('Без фото')),
                      ],
                      onChanged: (value) {
                        setState(() => _hasPhoto = value ?? 'with');
                      },
                    ),
                    const SizedBox(height: 12),
                    DropdownButtonFormField<String>(
                      key: ValueKey('pageSize-$_pageSize'),
                      initialValue: _pageSize,
                      decoration: const InputDecoration(
                        labelText: 'Отображение запчастей',
                      ),
                      items: const [
                        DropdownMenuItem(
                          value: 'all',
                          child: Text('Все (бесконечная лента)'),
                        ),
                        DropdownMenuItem(
                          value: '20',
                          child: Text('20 на страницу'),
                        ),
                        DropdownMenuItem(
                          value: '50',
                          child: Text('50 на страницу'),
                        ),
                        DropdownMenuItem(
                          value: '100',
                          child: Text('100 на страницу'),
                        ),
                      ],
                      onChanged: (value) {
                        setState(() => _pageSize = value ?? 'all');
                      },
                    ),
                  ],
                ),

                // 2. Кузов и ДВС
                ListView(
                  padding: EdgeInsets.fromLTRB(20, 16, 20, keyboardInset + 20),
                  children: [
                    VehiclePickerField(
                      controller: _bodyBrandController,
                      label: 'Марка кузова',
                      options: bodyOptions,
                      hint: _brandController.text.trim().isEmpty ? 'Сначала выберите бренд' : null,
                      onSelected: (_) => setState(() {}),
                    ),
                    VehiclePickerField(
                      controller: _engineBrandController,
                      label: 'Марка двигателя',
                      options: engineOptions,
                      hint: _brandController.text.trim().isEmpty ? 'Сначала выберите бренд' : null,
                      onSelected: (_) => setState(() {}),
                    ),
                    TextField(
                      controller: _vinController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'VIN / Номер кузова',
                        hintText: 'WBA…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _carReleasePeriodController,
                      keyboardType: TextInputType.number,
                      inputFormatters: const [CarReleasePeriodFormatter()],
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Период выпуска автомобиля',
                        hintText: '2001-2007…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _numberController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Номер детали',
                        hintText: '51117188830…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _oemCodeController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'OEM код',
                        hintText: '17117559273…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _defectController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Дефект',
                        hintText: 'Царапины, трещина…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _colorController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Цвет',
                        hintText: 'Черный, серебристый…',
                      ),
                    ),
                  ],
                ),

                // 3. КПП и привод
                ListView(
                  padding: EdgeInsets.fromLTRB(20, 16, 20, keyboardInset + 20),
                  children: [
                    DropdownButtonFormField<String>(
                      key: ValueKey('transmission-$_transmission'),
                      initialValue: _transmission,
                      isExpanded: true,
                      decoration: const InputDecoration(labelText: 'Трансмиссия'),
                      items: [
                        const DropdownMenuItem(value: '', child: Text('Все типы трансмиссии')),
                        ...{
                          ...transmissionCatalogOptions,
                          'АКПП',
                          'МКПП',
                          'Вариатор',
                          'Робот',
                          if (_transmission.isNotEmpty) _transmission,
                        }.map((t) => DropdownMenuItem(value: t, child: Text(t))),
                      ],
                      onChanged: (value) => setState(() => _transmission = value ?? ''),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _transmissionModelController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Модель КПП',
                        hintText: 'U140F, RE4F04B…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    DropdownButtonFormField<String>(
                      key: ValueKey('drive-$_drive'),
                      initialValue: _drive,
                      isExpanded: true,
                      decoration: const InputDecoration(labelText: 'Привод'),
                      items: [
                        const DropdownMenuItem(value: '', child: Text('Все приводы')),
                        ...{
                          ...driveCatalogOptions,
                          'Передний',
                          'Задний',
                          'Полный',
                          if (_drive.isNotEmpty) _drive,
                        }.map((d) => DropdownMenuItem(value: d, child: Text(d))),
                      ],
                      onChanged: (value) => setState(() => _drive = value ?? ''),
                    ),
                    const SizedBox(height: 12),
                    DropdownButtonFormField<String>(
                      key: ValueKey('frontRear-$_frontRear'),
                      initialValue: _frontRear,
                      isExpanded: true,
                      decoration: const InputDecoration(labelText: 'Перед / зад'),
                      items: [
                        const DropdownMenuItem(value: '', child: Text('Все расположения')),
                        const DropdownMenuItem(value: 'F', child: Text('F (Перед)')),
                        const DropdownMenuItem(value: 'R', child: Text('R (Зад)')),
                        const DropdownMenuItem(value: 'перед / зад', child: Text('Перед / зад')),
                        if (_frontRear.isNotEmpty &&
                            _frontRear != 'F' &&
                            _frontRear != 'R' &&
                            _frontRear != 'перед / зад')
                          DropdownMenuItem(value: _frontRear, child: Text(_frontRear)),
                      ],
                      onChanged: (value) => setState(() => _frontRear = value ?? ''),
                    ),
                    const SizedBox(height: 12),
                    DropdownButtonFormField<String>(
                      key: ValueKey('leftRight-$_leftRight'),
                      initialValue: _leftRight,
                      isExpanded: true,
                      decoration: const InputDecoration(labelText: 'Право / лево'),
                      items: [
                        const DropdownMenuItem(value: '', child: Text('Все стороны')),
                        const DropdownMenuItem(value: 'L', child: Text('L (Лево)')),
                        const DropdownMenuItem(value: 'R', child: Text('R (Право)')),
                        const DropdownMenuItem(value: 'лево / право', child: Text('Лево / право')),
                        if (_leftRight.isNotEmpty &&
                            _leftRight != 'L' &&
                            _leftRight != 'R' &&
                            _leftRight != 'лево / право')
                          DropdownMenuItem(value: _leftRight, child: Text(_leftRight)),
                      ],
                      onChanged: (value) => setState(() => _leftRight = value ?? ''),
                    ),
                    const SizedBox(height: 12),
                    DropdownButtonFormField<String>(
                      key: ValueKey('topBottom-$_topBottom'),
                      initialValue: _topBottom,
                      isExpanded: true,
                      decoration: const InputDecoration(labelText: 'Верх / низ'),
                      items: [
                        const DropdownMenuItem(value: '', child: Text('Все положения')),
                        const DropdownMenuItem(value: 'Верх', child: Text('Верх')),
                        const DropdownMenuItem(value: 'Низ', child: Text('Низ')),
                        const DropdownMenuItem(value: 'Середина', child: Text('Середина')),
                        const DropdownMenuItem(value: 'верх / низ', child: Text('Верх / низ')),
                        if (_topBottom.isNotEmpty &&
                            _topBottom != 'Верх' &&
                            _topBottom != 'Низ' &&
                            _topBottom != 'Середина' &&
                            _topBottom != 'верх / низ')
                          DropdownMenuItem(value: _topBottom, child: Text(_topBottom)),
                      ],
                      onChanged: (value) => setState(() => _topBottom = value ?? ''),
                    ),
                  ],
                ),

                // 4. Склад
                ListView(
                  padding: EdgeInsets.fromLTRB(20, 16, 20, keyboardInset + 20),
                  children: [
                    VehiclePickerField(
                      controller: _locationController,
                      label: 'Местоположение',
                      options: shelves,
                      hint: 'Стеллаж A-12…',
                      onSelected: (_) => setState(() {}),
                    ),
                    const SizedBox(height: 12),
                    DropdownButtonFormField<String>(
                      key: ValueKey('filter_address_${_addressController.text.trim()}'),
                      initialValue: const [
                        '',
                        'Томск, Профсоюзная 2/11',
                        'г. Томск, пос. Кузовлево, ул. Заречная, 36',
                      ].contains(_addressController.text.trim())
                          ? _addressController.text.trim()
                          : '',
                      isExpanded: true,
                      decoration: const InputDecoration(
                        labelText: 'Адрес склада',
                      ),
                      items: const [
                        DropdownMenuItem(
                          value: '',
                          child: Text('Все склады'),
                        ),
                        DropdownMenuItem(
                          value: 'Томск, Профсоюзная 2/11',
                          child: Text(
                            'Томск, Профсоюзная 2/11',
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                        DropdownMenuItem(
                          value: 'г. Томск, пос. Кузовлево, ул. Заречная, 36',
                          child: Text(
                            'г. Томск, пос. Кузовлево, ул. Заречная, 36',
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                      ],
                      onChanged: (val) {
                        setState(() {
                          _addressController.text = val ?? '';
                        });
                      },
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _salesmanController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(labelText: 'Продавец'),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _manufacturerController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Производитель',
                        hintText: 'Bosch, Denso, Lemforder…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _manufacturerCodeController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Код производителя',
                        hintText: 'Код производителя…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _supplierCodeController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Код поставки',
                        hintText: 'Код поставки…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _wearPercentageController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Процент износа',
                        hintText: '5%, 10%…',
                      ),
                    ),
                  ],
                ),

                // 5. Шины и диски
                ListView(
                  padding: EdgeInsets.fromLTRB(20, 16, 20, keyboardInset + 20),
                  children: [
                    DropdownButtonFormField<String>(
                      key: ValueKey('season-$_season'),
                      initialValue: _season,
                      isExpanded: true,
                      decoration: const InputDecoration(labelText: 'Сезонность шин'),
                      items: [
                        const DropdownMenuItem(value: '', child: Text('Все сезоны')),
                        const DropdownMenuItem(value: 'Зимние', child: Text('Зимние')),
                        const DropdownMenuItem(value: 'Летние', child: Text('Летние')),
                        const DropdownMenuItem(value: 'Всесезонные', child: Text('Всесезонные')),
                        if (_season.isNotEmpty &&
                            _season != 'Зимние' &&
                            _season != 'Летние' &&
                            _season != 'Всесезонные')
                          DropdownMenuItem(value: _season, child: Text(_season)),
                      ],
                      onChanged: (value) => setState(() => _season = value ?? ''),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _diameterController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Диаметр',
                        hintText: 'R15, R16, R17…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _widthController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Ширина шины',
                        hintText: '205, 215, 225…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _profileController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Профиль шины',
                        hintText: '55, 60, 65…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _tireQuantityController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Количество шин',
                        hintText: '4 шт, пара…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _drillingController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Сверловка (PCD)',
                        hintText: '5x114.3, 4x100…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _offsetController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Вылет (ET)',
                        hintText: 'ET45, ET38…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _centerHoleDiameterController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Диаметр ЦО (DIA)',
                        hintText: '60.1, 67.1…',
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _tireModelController,
                      onChanged: (_) => setState(() {}),
                      decoration: const InputDecoration(
                        labelText: 'Модель шины',
                        hintText: 'Hakkapeliitta 8, Ice Cruiser…',
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
          Container(
            padding: EdgeInsets.fromLTRB(16, 12, 16, 12 + MediaQuery.paddingOf(context).bottom),
            decoration: BoxDecoration(
              color: Theme.of(context).cardColor,
              border: Border(
                top: BorderSide(
                  color: Theme.of(context).dividerColor.withValues(alpha: 0.25),
                ),
              ),
            ),
            child: Row(
              children: [
                Expanded(
                  child: OutlinedButton.icon(
                    onPressed: _reset,
                    icon: const Icon(LucideIcons.rotate_ccw),
                    label: const Text('Сбросить'),
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: FilledButton.icon(
                    onPressed: _apply,
                    icon: const Icon(LucideIcons.check),
                    label: Text(
                      _totalFiltersCount > 0
                          ? 'Применить ($_totalFiltersCount)'
                          : 'Применить',
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _PartCard extends StatelessWidget {
  final Part part;
  final bool selected;
  final bool selectionMode;
  final VoidCallback onTap;
  final VoidCallback onLongPress;

  const _PartCard({
    required this.part,
    required this.selected,
    required this.selectionMode,
    required this.onTap,
    required this.onLongPress,
  });

  @override
  Widget build(BuildContext context) {
    final photoUrl = part.photos.isNotEmpty
        ? apiClient.resolveUrl(part.photos.first)
        : null;
    final positions = _positionParts(part);
    final carLabel = [
      part.brand,
      part.model,
    ].where((e) => e != null && e.isNotEmpty).join(' • ');

    void openMenu([PartPropertyTarget? target]) {
      showPartContextSheet(
        context,
        part: part,
        target: target,
        onSelectPart: selectionMode ? null : onLongPress,
      );
    }

    return Card(
      color: selected ? AppTheme.primaryColor.withValues(alpha: 0.18) : null,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(20),
        side: selected
            ? const BorderSide(color: AppTheme.primaryColor, width: 2)
            : BorderSide.none,
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(20),
        onTap: onTap,
        onLongPress: onLongPress,
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Row(
            children: [
              // Фото
              GestureDetector(
                onTap: part.photos.isNotEmpty
                    ? () => PhotoViewerDialog.show(
                          context,
                          photos: part.photos,
                          title: part.name,
                        )
                    : null,
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(14),
                  child: photoUrl != null
                      ? CachedNetworkImage(
                          imageUrl: photoUrl,
                          width: 76,
                          height: 76,
                          fit: BoxFit.cover,
                          placeholder: (ctx, url) => Container(
                            width: 76,
                            height: 76,
                            color: AppTheme.surfaceColor,
                            child: const Icon(
                              LucideIcons.image,
                              color: Colors.white24,
                            ),
                          ),
                          errorWidget: (ctx, url, err) => _placeholder(),
                        )
                      : _placeholder(),
                ),
              ),
              const SizedBox(width: 14),
              // Инфо
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      part.name,
                      style: const TextStyle(
                        fontSize: 15,
                        fontWeight: FontWeight.w700,
                        color: Colors.white,
                      ),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
                    const SizedBox(height: 4),
                    if (carLabel.isNotEmpty)
                      GestureDetector(
                        onLongPress: selectionMode
                            ? null
                            : () => openMenu(
                                  PartPropertyTarget(
                                    label: 'Автомобиль',
                                    value: carLabel,
                                    code: 'car',
                                  ),
                                ),
                        child: Text(
                          carLabel,
                          style: const TextStyle(
                            color: AppTheme.mutedColor,
                            fontSize: 12,
                          ),
                        ),
                      ),
                    if (positions.isNotEmpty) ...[
                      const SizedBox(height: 4),
                      GestureDetector(
                        onLongPress: selectionMode
                            ? null
                            : () => openMenu(
                                  PartPropertyTarget(
                                    label: 'Положение',
                                    value: positions.join(' '),
                                  ),
                                ),
                        child: Container(
                          padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                          decoration: BoxDecoration(
                            color: const Color(0xFF0284C7).withValues(alpha: 0.18),
                            borderRadius: BorderRadius.circular(6),
                            border: Border.all(
                              color: const Color(0xFF38BDF8).withValues(alpha: 0.4),
                              width: 0.5,
                            ),
                          ),
                          child: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              const Icon(
                                LucideIcons.compass,
                                size: 11,
                                color: Color(0xFF38BDF8),
                              ),
                              const SizedBox(width: 4),
                              Flexible(
                                child: Text(
                                  positions.join(' • '),
                                  style: const TextStyle(
                                    color: Color(0xFF38BDF8),
                                    fontSize: 11,
                                    fontWeight: FontWeight.w600,
                                  ),
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ],
                    const SizedBox(height: 4),
                    Wrap(
                      spacing: 6,
                      runSpacing: 5,
                      children: [
                        if (part.bodyBrand != null && part.bodyBrand!.trim().isNotEmpty)
                          GestureDetector(
                            onLongPress: selectionMode
                                ? null
                                : () => openMenu(
                                      PartPropertyTarget(
                                        label: 'Марка кузова',
                                        value: part.bodyBrand!.trim(),
                                        code: 'body_brand',
                                      ),
                                    ),
                            child: _chip(part.bodyBrand!.trim(), AppTheme.primaryColor),
                          ),
                        if (part.location.isNotEmpty)
                          GestureDetector(
                            onLongPress: selectionMode
                                ? null
                                : () => openMenu(
                                      PartPropertyTarget(
                                        label: 'Место',
                                        value: part.location,
                                        code: 'location',
                                      ),
                                    ),
                            child: _chip(part.location, AppTheme.successColor),
                          ),
                      ],
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              if (selectionMode) ...[
                Checkbox(value: selected, onChanged: (_) => onTap()),
                const SizedBox(width: 4),
              ],
              // Цена и количество
              Column(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  GestureDetector(
                    onLongPress: selectionMode || part.price <= 0
                        ? null
                        : () => openMenu(
                              PartPropertyTarget(
                                label: 'Цена',
                                value: part.price.toStringAsFixed(0),
                                code: 'price',
                                searchable: false,
                              ),
                            ),
                    child: Text(
                      part.price > 0
                          ? '${part.price.toStringAsFixed(0)} ₽'
                          : 'отсутствует',
                      style: TextStyle(
                        color: part.price > 0
                            ? AppTheme.primaryColor
                            : AppTheme.warningColor,
                        fontWeight: FontWeight.bold,
                        fontSize: part.price > 0 ? 15 : 13,
                      ),
                    ),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    '${part.quantity} шт.',
                    style: TextStyle(
                      color: part.quantity > 0
                          ? AppTheme.mutedColor
                          : AppTheme.dangerColor,
                      fontSize: 12,
                    ),
                  ),
                  if (!selectionMode) ...[
                    const SizedBox(height: 4),
                    InkWell(
                      borderRadius: BorderRadius.circular(8),
                      onTap: () => openMenu(),
                      child: const Padding(
                        padding: EdgeInsets.all(4),
                        child: Icon(
                          LucideIcons.ellipsis_vertical,
                          size: 16,
                          color: AppTheme.mutedColor,
                        ),
                      ),
                    ),
                  ],
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }

  String _formatFrontRear(String? v) {
    if (v == null) return '';
    final trimmed = v.trim();
    if (trimmed.isEmpty) return '';
    final upper = trimmed.toUpperCase();
    if (upper == 'F' || upper.startsWith('F ') || upper == 'ПЕРЕД') return 'Перед';
    if (upper == 'R' || upper.startsWith('R ') || upper == 'ЗАД') return 'Зад';
    return trimmed;
  }

  String _formatLeftRight(String? v) {
    if (v == null) return '';
    final trimmed = v.trim();
    if (trimmed.isEmpty) return '';
    final upper = trimmed.toUpperCase();
    if (upper == 'L' || upper.startsWith('L ') || upper == 'ЛЕВО') return 'Лево';
    if (upper == 'R' || upper.startsWith('R ') || upper == 'ПРАВО') return 'Право';
    return trimmed;
  }

  String _formatTopBottom(String? v) {
    if (v == null) return '';
    return v.trim();
  }

  List<String> _positionParts(Part part) {
    final list = <String>[];
    final fr = _formatFrontRear(part.frontRear);
    if (fr.isNotEmpty) list.add(fr);
    final lr = _formatLeftRight(part.leftRight);
    if (lr.isNotEmpty) list.add(lr);
    final tb = _formatTopBottom(part.topBottom);
    if (tb.isNotEmpty) list.add(tb);
    return list;
  }

  Widget _placeholder() => Container(
    width: 76,
    height: 76,
    color: AppTheme.surfaceColor,
    child: const Icon(LucideIcons.car, color: Colors.white24),
  );

  Widget _chip(String label, Color color) => Container(
    padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
    decoration: BoxDecoration(
      color: color.withValues(alpha: 0.15),
      borderRadius: BorderRadius.circular(20),
      border: Border.all(color: color.withValues(alpha: 0.4), width: 0.5),
    ),
    child: Text(label, style: TextStyle(color: color, fontSize: 11)),
  );
}

class _SelectionBar extends StatelessWidget {
  final bool isAllMatching;
  final int selectedCount;
  final int totalCount;
  final int displayCount;
  final VoidCallback onSelectAllByQuery;
  final VoidCallback onSelectPage;
  final VoidCallback onDeselectAll;
  final VoidCallback onSwitchToPageOnly;

  const _SelectionBar({
    required this.isAllMatching,
    required this.selectedCount,
    required this.totalCount,
    required this.displayCount,
    required this.onSelectAllByQuery,
    required this.onSelectPage,
    required this.onDeselectAll,
    required this.onSwitchToPageOnly,
  });

  @override
  Widget build(BuildContext context) {
    if (isAllMatching) {
      return Container(
        width: double.infinity,
        margin: const EdgeInsets.fromLTRB(12, 0, 12, 6),
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
        decoration: BoxDecoration(
          color: AppTheme.primaryColor.withValues(alpha: 0.12),
          borderRadius: BorderRadius.circular(10),
          border: Border.all(
            color: AppTheme.primaryColor.withValues(alpha: 0.35),
          ),
        ),
        child: Row(
          children: [
            const Icon(LucideIcons.layers, size: 18, color: AppTheme.primaryColor),
            const SizedBox(width: 8),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(
                    'Выбраны ВСЕ в поиске ($totalCount шт.)',
                    style: const TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.bold,
                      color: AppTheme.primaryColor,
                    ),
                  ),
                  const Text(
                    'Действия применятся ко всем подходящим деталям на сервере',
                    style: TextStyle(
                      fontSize: 10.5,
                      color: AppTheme.mutedColor,
                    ),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                ],
              ),
            ),
            const SizedBox(width: 4),
            TextButton(
              style: TextButton.styleFrom(
                visualDensity: VisualDensity.compact,
                padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
              ),
              onPressed: onSwitchToPageOnly,
              child: Text(
                'Только экран ($displayCount)',
                style: const TextStyle(fontSize: 11, fontWeight: FontWeight.w600),
              ),
            ),
          ],
        ),
      );
    }

    return Container(
      width: double.infinity,
      margin: const EdgeInsets.fromLTRB(12, 0, 12, 6),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
      decoration: BoxDecoration(
        color: Theme.of(context).cardColor,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: Theme.of(context).dividerColor.withValues(alpha: 0.5),
        ),
      ),
      child: Row(
        children: [
          Icon(LucideIcons.circle_check, size: 16, color: Theme.of(context).primaryColor),
          const SizedBox(width: 8),
          Text(
            'На экране: $selectedCount из $displayCount',
            style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w500),
          ),
          const Spacer(),
          TextButton.icon(
            style: TextButton.styleFrom(
              visualDensity: VisualDensity.compact,
              padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
            ),
            icon: const Icon(LucideIcons.layers, size: 14),
            label: Text(
              'Все в поиске ($totalCount)',
              style: const TextStyle(fontSize: 11, fontWeight: FontWeight.bold),
            ),
            onPressed: onSelectAllByQuery,
          ),
        ],
      ),
    );
  }
}

class _BulkActionBar extends StatelessWidget {
  final int count;
  final int? totalCount;
  final bool isAllMatching;
  final bool enabled;
  final VoidCallback onOrder;
  final VoidCallback onEdit;
  final VoidCallback onDelete;

  const _BulkActionBar({
    required this.count,
    this.totalCount,
    this.isAllMatching = false,
    required this.enabled,
    required this.onOrder,
    required this.onEdit,
    required this.onDelete,
  });

  @override
  Widget build(BuildContext context) => SafeArea(
    child: Material(
      elevation: 12,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(8, 8, 8, 10),
        child: Row(
          children: [
            if (!isAllMatching)
              Expanded(
                child: _action(
                  LucideIcons.shopping_cart,
                  'Заказать ($count)',
                  enabled ? onOrder : null,
                ),
              ),
            Expanded(
              child: _action(
                LucideIcons.pencil,
                isAllMatching ? 'Изменить все (${totalCount ?? count})' : 'Изменить',
                enabled ? onEdit : null,
              ),
            ),
            Expanded(
              child: _action(
                LucideIcons.trash,
                isAllMatching ? 'Удалить все (${totalCount ?? count})' : 'Удалить',
                enabled ? onDelete : null,
                danger: true,
              ),
            ),
          ],
        ),
      ),
    ),
  );

  Widget _action(
    IconData icon,
    String label,
    VoidCallback? onPressed, {
    bool danger = false,
  }) => TextButton.icon(
    onPressed: onPressed,
    style: danger
        ? TextButton.styleFrom(foregroundColor: AppTheme.dangerColor)
        : null,
    icon: Icon(icon),
    label: Text(label),
  );
}

class _Pagination extends StatelessWidget {
  final int current;
  final int total;
  final bool canPrev;
  final bool canNext;
  final VoidCallback onPrev;
  final VoidCallback onNext;
  const _Pagination({
    required this.current,
    required this.total,
    required this.canPrev,
    required this.canNext,
    required this.onPrev,
    required this.onNext,
  });

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          IconButton(
            icon: const Icon(LucideIcons.chevron_left),
            onPressed: canPrev ? onPrev : null,
          ),
          Text(
            '$current / $total',
            style: const TextStyle(color: Colors.white70),
          ),
          IconButton(
            icon: const Icon(LucideIcons.chevron_right),
            onPressed: canNext ? onNext : null,
          ),
        ],
      ),
    );
  }
}

class _ScannerModal extends StatefulWidget {
  final void Function(String) onScan;
  const _ScannerModal({required this.onScan});

  @override
  State<_ScannerModal> createState() => _ScannerModalState();
}

class _ScannerModalState extends State<_ScannerModal> {
  final MobileScannerController _controller = MobileScannerController();

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Colors.black,
      appBar: AppBar(
        backgroundColor: Colors.black,
        title: const Text(
          'Сканирование кода',
          style: TextStyle(color: Colors.white),
        ),
        leading: IconButton(
          icon: const Icon(LucideIcons.x, color: Colors.white),
          onPressed: () => Navigator.pop(context),
        ),
        actions: [
          IconButton(
            icon: ValueListenableBuilder(
              valueListenable: _controller,
              builder: (context, state, child) {
                switch (state.torchState) {
                  case TorchState.off:
                    return const Icon(LucideIcons.zap_off, color: Colors.white54);
                  case TorchState.on:
                    return const Icon(LucideIcons.zap, color: Colors.amber);
                  default:
                    return const Icon(LucideIcons.zap_off, color: Colors.white54);
                }
              },
            ),
            onPressed: () => _controller.toggleTorch(),
          ),
          IconButton(
            icon: ValueListenableBuilder(
              valueListenable: _controller,
              builder: (context, state, child) {
                switch (state.cameraDirection) {
                  case CameraFacing.front:
                    return const Icon(LucideIcons.switch_camera, color: Colors.white);
                  case CameraFacing.back:
                    return const Icon(LucideIcons.switch_camera, color: Colors.white);
                  default:
                    return const Icon(LucideIcons.switch_camera, color: Colors.white);
                }
              },
            ),
            onPressed: () => _controller.switchCamera(),
          ),
        ],
      ),
      body: Stack(
        children: [
          MobileScanner(
            controller: _controller,
            onDetect: (capture) {
              final List<Barcode> barcodes = capture.barcodes;
              for (final barcode in barcodes) {
                final String? rawValue = barcode.rawValue;
                if (rawValue != null && rawValue.isNotEmpty) {
                  HapticFeedback.mediumImpact();
                  widget.onScan(rawValue);
                  break;
                }
              }
            },
          ),
          Center(
            child: Container(
              width: 250,
              height: 250,
              decoration: BoxDecoration(
                border: Border.all(color: AppTheme.primaryColor, width: 3),
                borderRadius: BorderRadius.circular(16),
                color: Colors.transparent,
              ),
            ),
          ),
          const Positioned(
            bottom: 40,
            left: 20,
            right: 20,
            child: Text(
              'Поместите QR-код или штрих-код в рамку',
              textAlign: TextAlign.center,
              style: TextStyle(color: Colors.white70, fontSize: 14),
            ),
          ),
        ],
      ),
    );
  }
}
