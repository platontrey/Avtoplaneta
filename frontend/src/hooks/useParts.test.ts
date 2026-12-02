/*
 * Copyright (c) 2025-2026 Avtoplaneta. All rights reserved.
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { QueryClient } from '@tanstack/react-query';
import { invalidatePartsQueries, partsKeys } from './useParts';
import type { InventoryPageResponse, Part } from '@/features/parts/types';

function createSamplePart(overrides: Partial<Part> = {}): Part {
  return {
    id: 42,
    name: 'Бампер передний',
    quantity: 1,
    description: '',
    category: 'Кузов снаружи',
    price: 5000,
    salesman: '',
    location: 'A-1',
    address: 'Томск, Профсоюзная 2/11',
    status: true,
    brand: 'Toyota',
    model: 'Camry',
    vin: '',
    color: 'Белый',
    ...overrides,
  };
}

describe('invalidatePartsQueries', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.runOnlyPendingTimers();
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('updates list and detail caches optimistically and schedules follow-up revalidation for single part', () => {
    const queryClient = new QueryClient();
    const initialPart = createSamplePart();

    queryClient.setQueryData(partsKeys.detail(42), initialPart);
    queryClient.setQueryData(partsKeys.list({ color: 'Белый' }), [initialPart]);
    queryClient.setQueryData(
      [...partsKeys.lists(), 'infinite', { color: 'Белый' }],
      {
        pages: [{ parts: [initialPart], total: 1, limit: 20, has_more: false } as InventoryPageResponse],
        pageParams: [''],
      },
    );

    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

    invalidatePartsQueries(queryClient, {
      partId: 42,
      updatedPart: { id: 42, color: 'Черный', name: 'Бампер рестайл' },
    });

    const cachedDetail = queryClient.getQueryData<Part>(partsKeys.detail(42));
    expect(cachedDetail?.color).toBe('Черный');
    expect(cachedDetail?.name).toBe('Бампер рестайл');

    const cachedList = queryClient.getQueryData<Part[]>(partsKeys.list({ color: 'Белый' }));
    expect(cachedList?.[0]?.color).toBe('Черный');

    const cachedInfinite = queryClient.getQueryData<{ pages: InventoryPageResponse[] }>([
      ...partsKeys.lists(),
      'infinite',
      { color: 'Белый' },
    ]);
    expect(cachedInfinite?.pages[0].parts[0].color).toBe('Черный');

    // Немедленный запуск: lists + detail(42)
    expect(invalidateSpy).toHaveBeenCalledTimes(2);

    // Первый отложенный цикл (450мс)
    vi.advanceTimersByTime(450);
    expect(invalidateSpy).toHaveBeenCalledTimes(4);

    // Второй отложенный цикл (1600мс)
    vi.advanceTimersByTime(1150);
    expect(invalidateSpy).toHaveBeenCalledTimes(6);

    queryClient.clear();
  });

  it('deduplicates follow-up revalidation timers across rapid mutations', () => {
    const queryClient = new QueryClient();
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

    invalidatePartsQueries(queryClient, { partId: 42 });
    vi.advanceTimersByTime(200);
    invalidatePartsQueries(queryClient, { partId: 42 });

    // 2 немедленных вызова (lists + detail) * 2 = 4; таймеры первого вызова отменены
    expect(invalidateSpy).toHaveBeenCalledTimes(4);

    // В точке 450мс от первого вызова (+250мс от второго) повторной инвалидации ещё быть не должно
    vi.advanceTimersByTime(250);
    expect(invalidateSpy).toHaveBeenCalledTimes(4);

    // В точке 450мс от второго вызова (+200мс) срабатывает один отложенный цикл
    vi.advanceTimersByTime(200);
    expect(invalidateSpy).toHaveBeenCalledTimes(6);

    // В точке 1600мс от второго вызова (+1150мс) срабатывает второй отложенный цикл
    vi.advanceTimersByTime(1150);
    expect(invalidateSpy).toHaveBeenCalledTimes(8);

    queryClient.clear();
  });

  it('uses bulk delays and invalidates all details for bulk operations', () => {
    const queryClient = new QueryClient();
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

    invalidatePartsQueries(queryClient, { bulk: true });
    expect(invalidateSpy).toHaveBeenCalledTimes(2);
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: partsKeys.lists() });
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: partsKeys.details() });

    vi.advanceTimersByTime(699);
    expect(invalidateSpy).toHaveBeenCalledTimes(2);

    vi.advanceTimersByTime(1);
    expect(invalidateSpy).toHaveBeenCalledTimes(4);

    vi.advanceTimersByTime(1800);
    expect(invalidateSpy).toHaveBeenCalledTimes(6);

    queryClient.clear();
  });
});
