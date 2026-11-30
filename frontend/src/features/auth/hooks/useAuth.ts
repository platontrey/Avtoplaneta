/*
 * Copyright (c) 2025 Avtoplaneta. All rights reserved.
 */

import { useQueryClient } from '@tanstack/react-query';
import { useCallback } from 'react';

import type { LoginCredentials, AuthState } from '../types';
import { authApi } from '../api/authApi';
import { logUserActivity } from '@/features/admin/api/adminApi';
import { AUTH_ME_QUERY_KEY, useCurrentUser } from './useCurrentUser';
import { setCsrfToken, ensureCsrfToken } from '@/lib/csrf';

export interface UseAuthReturn extends AuthState {
  loading: boolean;
  login: (credentials: LoginCredentials) => Promise<void>;
  logout: () => Promise<void>;
  handleLogout: () => Promise<void>;
  checkAuthStatus: () => Promise<void>;
}

/**
 * Единый хук управления состоянием аутентификации пользователя.
 * Использует общий кэш React Query (AUTH_ME_QUERY_KEY) и фиксирует события в журнале аудита.
 */
export function useAuth(): UseAuthReturn {
  const queryClient = useQueryClient();
  const { data: user = null, isLoading } = useCurrentUser();

  const checkAuthStatus = useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: AUTH_ME_QUERY_KEY });
  }, [queryClient]);

  const login = useCallback(
    async (credentials: LoginCredentials) => {
      const userData = await authApi.login(credentials);
      queryClient.setQueryData(AUTH_ME_QUERY_KEY, {
        ...userData,
        initials: userData.name
          ? userData.name
              .split(' ')
              .map((n) => n[0])
              .join('')
              .toUpperCase()
          : '',
      });
      localStorage.setItem('userId', userData.id.toString());
      const csrfToken = (userData as { csrf_token?: string }).csrf_token;
      if (csrfToken) {
        setCsrfToken(csrfToken);
      }
      await ensureCsrfToken();

      // Логируем успешный вход пользователя
      logUserActivity({
        action: 'login',
        resource_type: 'system',
        details: `Пользователь ${userData.name} (${userData.email || userData.username}) вошел в систему`,
      }).catch(console.warn);
    },
    [queryClient],
  );

  const logout = useCallback(async () => {
    try {
      if (user) {
        await logUserActivity({
          action: 'logout',
          resource_type: 'system',
          details: `Пользователь ${user.name} (${user.email || user.username}) вышел из системы`,
        }).catch(console.warn);
      }
      await authApi.logout();
    } catch (error) {
      console.error('Logout failed:', error);
    } finally {
      queryClient.setQueryData(AUTH_ME_QUERY_KEY, null);
      localStorage.removeItem('userId');
      setCsrfToken(null);
      window.location.href = '/login';
    }
  }, [queryClient, user]);

  return {
    user,
    isLoading,
    loading: isLoading,
    isAuthenticated: !!user,
    login,
    logout,
    handleLogout: logout,
    checkAuthStatus,
  };
}
