/*
 * Copyright (c) 2025 Avtoplaneta. All rights reserved.
 */

import { useQuery, useMutation, useQueryClient, useInfiniteQuery } from '@tanstack/react-query';
import type { QueryClient } from '@tanstack/react-query';
import { partsApi } from '@/features/parts/api/partsApi';
import type { InventoryPageResponse, Part } from '@/features/parts/types';
import { CACHE_TIERS } from '@/lib/queryClient';

/**
 * Ключи запросов для работы с запчастями
 */
export const partsKeys = {
  /** Базовый ключ для всех запросов запчастей */
  all: ['parts'] as const,
  /** Ключ для списков запчастей */
  lists: () => [...partsKeys.all, 'list'] as const,
  /** Ключ для списка с фильтрами */
  list: (filters: Record<string, unknown> | PartFilters) => [...partsKeys.lists(), filters] as const,
  /** Ключ для деталей запчастей */
  details: () => [...partsKeys.all, 'detail'] as const,
  /** Ключ для конкретной запчасти */
  detail: (id: number) => [...partsKeys.details(), id] as const,
};

function updatePartList(items: unknown[], updatedPart: Partial<Part> & { id: number }): unknown[] {
  return items.map((part) =>
    typeof part === 'object' && part !== null && 'id' in part && part.id === updatedPart.id
      ? { ...part, ...updatedPart }
      : part,
  );
}

function replacePartInCache(queryClient: QueryClient, updatedPart: Partial<Part> & { id: number }) {
  queryClient.setQueryData(partsKeys.detail(updatedPart.id), (oldData: Part | undefined) =>
    oldData ? { ...oldData, ...updatedPart } : updatedPart,
  );
  queryClient.setQueriesData({ queryKey: partsKeys.lists() }, (oldData: unknown) => {
    if (Array.isArray(oldData)) {
      return updatePartList(oldData, updatedPart);
    }

    if (
      oldData &&
      typeof oldData === 'object' &&
      'pages' in oldData &&
      Array.isArray((oldData as { pages: unknown[] }).pages)
    ) {
      const infiniteData = oldData as { pages: unknown[] };
      return {
        ...oldData,
        pages: infiniteData.pages.map((page) => {
          if (Array.isArray(page)) {
            return updatePartList(page, updatedPart);
          }
          if (
            page &&
            typeof page === 'object' &&
            'parts' in page &&
            Array.isArray((page as { parts: unknown[] }).parts)
          ) {
            const pageObj = page as InventoryPageResponse;
            return {
              ...pageObj,
              parts: updatePartList(pageObj.parts, updatedPart) as Part[],
            };
          }
          return page;
        }),
      };
    }

    return oldData;
  });
}

function isPartResponse(value: unknown): value is Part {
  return (
    typeof value === 'object' &&
    value !== null &&
    'id' in value &&
    typeof value.id === 'number'
  );
}

const followUpInvalidationTimers = new Set<ReturnType<typeof setTimeout>>();

function clearFollowUpInvalidationTimers() {
  for (const timer of followUpInvalidationTimers) {
    clearTimeout(timer);
  }
  followUpInvalidationTimers.clear();
}

export interface InvalidatePartsOptions {
  partId?: number;
  updatedPart?: Partial<Part> & { id: number };
  bulk?: boolean;
}

export function invalidatePartsQueries(
  queryClient: QueryClient,
  options?: InvalidatePartsOptions,
) {
  if (options?.updatedPart) {
    replacePartInCache(queryClient, options.updatedPart);
  }

  const runInvalidation = () => {
    void queryClient.invalidateQueries({ queryKey: partsKeys.lists() });
    if (options?.partId && options.partId > 0) {
      void queryClient.invalidateQueries({ queryKey: partsKeys.detail(options.partId) });
    } else {
      void queryClient.invalidateQueries({ queryKey: partsKeys.details() });
    }
  };

  runInvalidation();

  // Outbox асинхронно обновляет Elasticsearch после коммита в PostgreSQL:
  // дедуплицированная повторная ревалидация не даёт устаревшему ES-ответу застрять в кэше на 60с.
  clearFollowUpInvalidationTimers();
  const delays = options?.bulk ? [700, 2500] : [450, 1600];
  for (const delay of delays) {
    const timer = setTimeout(() => {
      followUpInvalidationTimers.delete(timer);
      runInvalidation();
    }, delay);
    followUpInvalidationTimers.add(timer);
  }
}

export interface PartFilters {
  /** Строка поиска */
  search?: string;
  /** Категория запчасти */
  category?: string;
  /** Бренд автомобиля */
  brand?: string;
  /** Модель автомобиля */
  model?: string;
  /** Местоположение */
  location?: string;
  /** Адрес склада */
  address?: string;
  /** Продавец */
  salesman?: string;
  /** Статус запчасти */
  status?: string;
  /** Фильтр по наличию фото */
  hasPhoto?: string;
  /** Номер детали */
  number?: string;
  /** OEM код */
  oem_code?: string;
  /** VIN / Номер кузова */
  vin?: string;
  /** Период выпуска автомобиля */
  car_release_period?: string;
  /** Марка кузова */
  body_brand?: string;
  /** Марка двигателя */
  engine_brand?: string;
  /** Год выпуска */
  car_release_date?: string;
  /** Трансмиссия */
  transmission?: string;
  /** Привод */
  drive?: string;
  /** Состояние */
  condition?: string;
  /** Производитель */
  manufacturer?: string;
  /** Дефект */
  defect?: string;
  /** Цвет */
  color?: string;
  /** Минимальная цена */
  min_price?: string;
  /** Максимальная цена */
  max_price?: string;
  /** Минимальное количество */
  min_quantity?: string;
  /** Максимальное количество */
  max_quantity?: string;
  /** Перед/зад */
  front_rear?: string;
  /** Право/лево */
  left_right?: string;
  /** Верх/низ */
  top_bottom?: string;
  /** Код производителя */
  manufacturer_code?: string;
  /** Код поставки */
  supplier_code?: string;
  /** Модель КПП */
  transmission_model?: string;
  /** Процент износа */
  wear_percentage?: string;
  /** Сезон */
  season?: string;
  /** Диаметр */
  diameter?: string;
  /** Ширина */
  width?: string;
  /** Профиль */
  profile?: string;
  /** Количество шин */
  tire_quantity?: string;
  /** Сверловка */
  drilling?: string;
  /** Вылет */
  offset?: string;
  /** Диаметр ЦО */
  center_hole_diameter?: string;
  /** Модель шины */
  tire_model?: string;
  /** Лимит результатов */
  limit?: number;
  /** Курсор для keyset/search_after пагинации */
  cursor?: string;
}

/**
 * Хук для получения списка запчастей с фильтрами
 * @param filters - Объект с фильтрами для поиска запчастей
 * @returns Объект с данными, состоянием загрузки и ошибками
 */
export function useParts(filters?: PartFilters) {
  console.log('useParts called with filters:', filters);
  return useQuery({
    queryKey: partsKeys.list(filters || {}),
    queryFn: () => {
      console.log('useParts queryFn executing with filters:', filters);
      return partsApi.getAll(filters || {});
    },
    ...CACHE_TIERS.CATALOG,
  });
}

/**
 * Хук для получения конкретной запчасти по ID
 */
export function usePart(id?: number | null) {
  return useQuery({
    queryKey: partsKeys.detail(id || 0),
    queryFn: () => partsApi.getById(id as number),
    enabled: typeof id === 'number' && id > 0,
    retry: false,
    ...CACHE_TIERS.CATALOG,
  });
}

/**
 * Хук для бесконечной прокрутки запчастей (cursor pagination)
 * @param filters - Объект с фильтрами для поиска запчастей
 * @returns Объект с данными, функциями для загрузки следующей страницы
 */
export function useInfiniteParts(filters?: Omit<PartFilters, 'limit' | 'cursor'>) {
  console.log('useInfiniteParts called with filters:', filters);
  return useInfiniteQuery({
    queryKey: [...partsKeys.lists(), 'infinite', filters || {}],
    queryFn: ({ pageParam }) => {
      console.log('useInfiniteParts queryFn executing with filters:', filters, 'cursor:', pageParam);
      return partsApi.getPage({
        ...filters,
        cursor: pageParam || undefined,
        limit: 20, // Фиксированный лимит для бесконечной прокрутки
      });
    },
    initialPageParam: '',
    getNextPageParam: (lastPage) =>
      lastPage.has_more && lastPage.next_cursor ? lastPage.next_cursor : undefined,
    ...CACHE_TIERS.CATALOG,
  });
}

/**
 * Хук для создания новой запчасти
 * @returns Мутационный объект для создания запчасти
 */
export function useCreatePart() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: partsApi.create,
    onSuccess: (createdPart) => {
      invalidatePartsQueries(queryClient, {
        partId: isPartResponse(createdPart) ? createdPart.id : undefined,
      });
    },
  });
}

/**
 * Хук для обновления существующей запчасти
 * @returns Мутационный объект для обновления запчасти
 */
export function useUpdatePart() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, data }: { id: number; data: Partial<Part> }) =>
      partsApi.update(id, data),
    onSuccess: (updatedPart, { id, data }) => {
      const resolved = isPartResponse(updatedPart) ? updatedPart : ({ ...data, id } as Part);
      invalidatePartsQueries(queryClient, {
        partId: id,
        updatedPart: resolved,
      });
    },
  });
}

/**
 * Хук для удаления запчасти
 * @returns Мутационный объект для удаления запчасти
 */
export function useDeletePart() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: partsApi.delete,
    onSuccess: (_data, id) => {
      invalidatePartsQueries(queryClient, { partId: id });
    },
    onError: (error) => {
      console.error('useDeletePart: onError called:', error);
    },
  });
}

/**
 * Хук для загрузки фото запчасти
 * @returns Мутационный объект для загрузки фото
 */
export function useUploadPartPhoto() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, file }: { id: number; file: File }) =>
      partsApi.uploadPhoto(id, file),
    onSuccess: (_photos, { id }) => {
      invalidatePartsQueries(queryClient, { partId: id });
    },
  });
}

/**
 * Хук для дублирования запчасти (создание копии без фото)
 * @returns Мутационный объект для дублирования запчасти
 */
export function useDuplicatePart() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: number) => partsApi.duplicate(id),
    onSuccess: (duplicated) => {
      invalidatePartsQueries(queryClient, {
        partId: isPartResponse(duplicated) ? duplicated.id : undefined,
      });
    },
    onError: (error) => {
      console.error('useDuplicatePart: onError called:', error);
    },
  });
}
