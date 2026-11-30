/*
 * Copyright (c) 2026 Avtoplaneta. All rights reserved.
 */

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_lucide/flutter_lucide.dart';
import '../../../app/theme.dart';
import '../../../core/models/part.dart';
import '../../../core/utils/drom_search.dart';

class PartPropertyTarget {
  final String label;
  final String value;
  final String? code;
  final bool searchable;
  final String searchValue;

  PartPropertyTarget({
    required this.label,
    required this.value,
    this.code,
    this.searchable = true,
  }) : searchValue = normalizeDromPropertyQuery(code, value);
}

String _truncatePreview(String text, [int maxLength = 28]) {
  final normalized = text.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (normalized.length <= maxLength) return normalized;
  return '${normalized.substring(0, maxLength - 1)}…';
}

Future<void> showPartContextSheet(
  BuildContext context, {
  required Part part,
  PartPropertyTarget? target,
  VoidCallback? onSelectPart,
}) async {
  HapticFeedback.lightImpact();

  final partDromQuery = buildBazaDromPartQuery(part);
  final oemCode = part.oemCode?.trim() ?? '';
  final carLabel = [
    part.brand,
    part.model,
    part.bodyBrand,
  ].whereType<String>().map((e) => e.trim()).where((e) => e.isNotEmpty).join(' • ');

  await showModalBottomSheet<void>(
    context: context,
    useSafeArea: true,
    isScrollControlled: true,
    backgroundColor: AppTheme.cardColor,
    shape: const RoundedRectangleBorder(
      borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
    ),
    builder: (sheetCtx) {
      return Padding(
        padding: const EdgeInsets.fromLTRB(16, 10, 16, 20),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Center(
              child: Container(
                width: 38,
                height: 4,
                margin: const EdgeInsets.only(bottom: 14),
                decoration: BoxDecoration(
                  color: AppTheme.borderColor,
                  borderRadius: BorderRadius.circular(2),
                ),
              ),
            ),
            Text(
              target != null ? target.label : part.name,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: Colors.white,
                fontSize: 16,
                fontWeight: FontWeight.w700,
              ),
            ),
            const SizedBox(height: 2),
            Text(
              target != null
                  ? target.value
                  : (carLabel.isNotEmpty ? carLabel : 'Действия с запчастью'),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: AppTheme.mutedColor,
                fontSize: 13,
              ),
            ),
            const SizedBox(height: 14),
            if (target != null) ...[
              _SheetActionTile(
                icon: LucideIcons.copy,
                label: 'Копировать «${_truncatePreview(target.value, 28)}»',
                highlighted: true,
                onTap: () {
                  Navigator.pop(sheetCtx);
                  Clipboard.setData(ClipboardData(text: target.value));
                  HapticFeedback.selectionClick();
                  if (context.mounted) {
                    ScaffoldMessenger.of(context).hideCurrentSnackBar();
                    ScaffoldMessenger.of(context).showSnackBar(
                      SnackBar(
                        content: Text('${target.label} скопирован: ${target.value}'),
                        duration: const Duration(seconds: 2),
                        behavior: SnackBarBehavior.floating,
                      ),
                    );
                  }
                },
              ),
              if (target.searchable && target.searchValue.isNotEmpty) ...[
                const SizedBox(height: 8),
                _SheetActionTile(
                  icon: LucideIcons.search,
                  trailingIcon: LucideIcons.external_link,
                  label:
                      'Искать «${_truncatePreview(target.searchValue, 22)}» в Базе Дром',
                  highlighted: true,
                  onTap: () {
                    Navigator.pop(sheetCtx);
                    openBazaDromSearch(target.searchValue, context);
                  },
                ),
              ],
              const Padding(
                padding: EdgeInsets.symmetric(vertical: 12),
                child: Divider(height: 1, color: AppTheme.borderColor),
              ),
            ],
            const Padding(
              padding: EdgeInsets.only(left: 4, bottom: 8),
              child: Text(
                'ЗАПЧАСТЬ',
                style: TextStyle(
                  color: AppTheme.mutedColor,
                  fontSize: 11,
                  fontWeight: FontWeight.w700,
                  letterSpacing: 0.8,
                ),
              ),
            ),
            if (partDromQuery.isNotEmpty) ...[
              _SheetActionTile(
                icon: LucideIcons.search,
                trailingIcon: LucideIcons.external_link,
                label: 'Найти запчасть в Базе Дром',
                onTap: () {
                  Navigator.pop(sheetCtx);
                  openBazaDromSearch(partDromQuery, context);
                },
              ),
              const SizedBox(height: 8),
            ],
            if (oemCode.isNotEmpty && target?.code != 'oem_code') ...[
              _SheetActionTile(
                icon: LucideIcons.search,
                trailingIcon: LucideIcons.external_link,
                label: 'Искать по OEM (${_truncatePreview(oemCode, 18)}) в Базе Дром',
                onTap: () {
                  Navigator.pop(sheetCtx);
                  openBazaDromSearch(oemCode, context);
                },
              ),
              const SizedBox(height: 8),
            ],
            _SheetActionTile(
              icon: LucideIcons.copy,
              label: 'Копировать информацию о запчасти',
              onTap: () {
                Navigator.pop(sheetCtx);
                Clipboard.setData(
                  ClipboardData(text: formatPartInfoForClipboard(part)),
                );
                HapticFeedback.lightImpact();
                if (context.mounted) {
                  ScaffoldMessenger.of(context).hideCurrentSnackBar();
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(
                      content: Text(
                        'Информация о запчасти скопирована в буфер обмена',
                      ),
                      duration: Duration(seconds: 2),
                      behavior: SnackBarBehavior.floating,
                    ),
                  );
                }
              },
            ),
            if (onSelectPart != null) ...[
              const SizedBox(height: 8),
              _SheetActionTile(
                icon: LucideIcons.check,
                label: 'Выбрать запчасть',
                muted: true,
                onTap: () {
                  Navigator.pop(sheetCtx);
                  onSelectPart();
                },
              ),
            ],
          ],
        ),
      );
    },
  );
}

class _SheetActionTile extends StatelessWidget {
  final IconData icon;
  final IconData? trailingIcon;
  final String label;
  final VoidCallback onTap;
  final bool highlighted;
  final bool muted;

  const _SheetActionTile({
    required this.icon,
    required this.label,
    required this.onTap,
    this.trailingIcon,
    this.highlighted = false,
    this.muted = false,
  });

  @override
  Widget build(BuildContext context) {
    final bgColor = highlighted
        ? AppTheme.elevatedColor
        : (muted ? Colors.transparent : AppTheme.surfaceColor);
    final borderColor = highlighted
        ? AppTheme.primaryColor.withValues(alpha: 0.35)
        : AppTheme.borderColor;
    final fgColor = muted ? AppTheme.mutedColor : Colors.white;

    return Material(
      color: bgColor,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(14),
        side: BorderSide(color: borderColor),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(14),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 13),
          child: Row(
            children: [
              Icon(
                icon,
                size: 18,
                color: highlighted ? AppTheme.primaryColor : fgColor,
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: fgColor,
                    fontSize: 14,
                    fontWeight: FontWeight.w500,
                  ),
                ),
              ),
              if (trailingIcon != null) ...[
                const SizedBox(width: 8),
                Icon(
                  trailingIcon,
                  size: 16,
                  color: AppTheme.mutedColor,
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}
