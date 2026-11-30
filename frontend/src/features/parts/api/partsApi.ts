/*
 * Copyright (c) 2025 Avtoplaneta. All rights reserved.
 */

import type { InventoryPageResponse, Part, Shelf } from '../types';
import type { PartFilters } from '@/hooks/useParts';
import { getAuthHeaders } from '@/lib/csrf';
import { safeFetchJson } from '@/lib/api';
import { logUserActivity } from '../../admin/api/adminApi';

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || '';

function buildInventoryUrl(filters?: PartFilters): string {
  const params = new URLSearchParams();
  if (filters) {
    for (const [key, value] of Object.entries(filters)) {
      if (value === undefined || value === null || value === '' || (key === 'hasPhoto' && value === 'all')) {
        continue;
      }
      if (key === 'limit' && typeof value === 'number' && value <= 0) {
        continue;
      }
      params.append(key, String(value));
    }
  }

  const queryString = params.toString();
  return `${API_BASE_URL}/api/v1/inventory${queryString ? '?' + queryString : ''}`;
}

export const partsApi = {
  // Get inventory page with cursor metadata
  getPage: async (filters?: PartFilters): Promise<InventoryPageResponse> => {
    const url = buildInventoryUrl(filters);
    const data = await safeFetchJson<Partial<InventoryPageResponse> | Part[]>(url, {
      credentials: 'include',
    });

    if (Array.isArray(data)) {
      return {
        parts: data,
        total: data.length,
        limit: filters?.limit ?? 20,
        has_more: false,
      };
    }

    const parts = data.parts || [];
    return {
      parts,
      total: data.total ?? parts.length,
      limit: data.limit ?? filters?.limit ?? 20,
      next_cursor: data.next_cursor || undefined,
      has_more: Boolean(data.has_more),
    };
  },

  // Get all parts with optional filters
  getAll: async (filters?: PartFilters): Promise<Part[]> => {
    const page = await partsApi.getPage(filters);
    return page.parts;
  },

  // Get single part by ID
  getById: async (id: number): Promise<Part> => {
    return safeFetchJson<Part>(`${API_BASE_URL}/api/v1/parts/item/${id}`, {
      credentials: 'include',
      headers: getAuthHeaders(),
    });
  },

  // Add new part
  create: async (partData: Omit<Part, 'id'>): Promise<Part> => {
    const result = await safeFetchJson<Part>(`${API_BASE_URL}/api/v1/parts`, {
      method: 'POST',
      headers: getAuthHeaders(),
      credentials: 'include',
      body: JSON.stringify(partData),
    });

    logUserActivity({
      action: 'create_part',
      resource_type: 'part',
      resource_id: result.id,
      details: `Создана запчасть "${result.name}" (ID: ${result.id})`,
    }).catch(console.warn);

    return result;
  },

  // Update part
  update: async (id: number, partData: Partial<Part>): Promise<Part> => {
    const result = await safeFetchJson<Part & { error?: string }>(`${API_BASE_URL}/api/v1/parts/${id}`, {
      method: 'PUT',
      headers: getAuthHeaders(),
      credentials: 'include',
      body: JSON.stringify(partData),
    });

    if (result.error) {
      throw new Error(result.error);
    }

    logUserActivity({
      action: 'update_part',
      resource_type: 'part',
      resource_id: id,
      details: `Обновлена запчасть ID: ${id}`,
    }).catch(console.warn);

    return result;
  },

  // Delete part
  delete: async (id: number): Promise<void> => {
    const response = await fetch(`${API_BASE_URL}/api/v1/parts/${id}`, {
      method: 'DELETE',
      headers: getAuthHeaders(),
      credentials: 'include',
    });

    if (!response.ok) {
      const errorText = await response.text();
      throw new Error(`Failed to delete part: ${errorText}`);
    }
  },

  // Upload part photo (добавляет в массив фото)
  uploadPhoto: async (id: number, photoFile: File): Promise<string[]> => {
    const formData = new FormData();
    formData.append('photo', photoFile);

    const headers = getAuthHeaders();
    delete headers['Content-Type'];

    const result = await safeFetchJson<{ photos?: string[]; photo?: string }>(
      `${API_BASE_URL}/api/v1/uploadpartphoto/${id}`,
      {
        method: 'POST',
        headers,
        credentials: 'include',
        body: formData,
      }
    );

    logUserActivity({
      action: 'upload_photo',
      resource_type: 'photo',
      resource_id: id,
      details: `Загружено фото для запчасти ID: ${id}`,
    }).catch(console.warn);

    return result.photos || (result.photo ? [result.photo] : []);
  },

  // Upload multiple photos
  uploadPhotos: async (id: number, photoFiles: File[]): Promise<string[]> => {
    const allPhotos: string[] = [];
    for (const file of photoFiles) {
      const photos = await partsApi.uploadPhoto(id, file);
      allPhotos.push(...photos);
    }
    return allPhotos;
  },

  // Duplicate part (creates an exact copy without photos)
  duplicate: async (id: number): Promise<Part> => {
    const result = await safeFetchJson<Part>(`${API_BASE_URL}/api/v1/parts/${id}/duplicate`, {
      method: 'POST',
      headers: getAuthHeaders(),
      credentials: 'include',
    });

    logUserActivity({
      action: 'duplicate_part',
      resource_type: 'part',
      resource_id: result.id,
      details: `Дублирована запчасть ID: ${id} -> новая ID: ${result.id} "${result.name}"`,
    }).catch(console.warn);

    return result;
  },

  // Shelves (Складские полки)
  getShelves: async (): Promise<Shelf[]> => {
    const data = await safeFetchJson<{ shelves?: Shelf[] } | Shelf[]>(`${API_BASE_URL}/api/v1/shelves`, {
      credentials: 'include',
    });
    return Array.isArray(data) ? data : data.shelves || [];
  },

  createShelf: async (name: string): Promise<Shelf> => {
    const result = await safeFetchJson<{ shelf: Shelf } | Shelf>(`${API_BASE_URL}/api/v1/admin/shelves`, {
      method: 'POST',
      headers: getAuthHeaders(),
      credentials: 'include',
      body: JSON.stringify({ name }),
    });
    return 'shelf' in result ? result.shelf : result;
  },

  deleteShelf: async (id: number): Promise<void> => {
    await safeFetchJson(`${API_BASE_URL}/api/v1/admin/shelves/${id}`, {
      method: 'DELETE',
      headers: getAuthHeaders(),
      credentials: 'include',
    });
  },
};
