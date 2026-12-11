/*
 * Copyright (c) 2025 Avtoplaneta. All rights reserved.
 */

import React from 'react';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import type { Order } from '@/lib/types';
import { calcOrderTotal } from '../utils/orderHelpers';

interface CompleteOrderDialogProps {
  order: Order | null;
  isOpen: boolean;
  onClose: () => void;
  onConfirm: (order: Order) => void;
  isPending?: boolean;
  error?: string | null;
}

export const CompleteOrderDialog: React.FC<CompleteOrderDialogProps> = ({
  order,
  isOpen,
  onClose,
  onConfirm,
  isPending = false,
  error = null,
}) => {
  return (
    <AlertDialog open={isOpen} onOpenChange={(open) => !open && !isPending && onClose()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Завершить сделку по заказу #{order?.id}?</AlertDialogTitle>
          <AlertDialogDescription>
            Заказанное количество будет списано со склада (если остаток запчасти исчерпан — карточка запчасти и её фото будут удалены из инвентаря), а сам заказ перейдёт во вкладку «История продаж» и учтётся в статистике на сумму{' '}
            <strong>₽{order ? calcOrderTotal(order).toLocaleString('ru-RU') : 0}</strong>.
          </AlertDialogDescription>
        </AlertDialogHeader>
        {error && (
          <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
            {error}
          </div>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel disabled={isPending}>Отмена</AlertDialogCancel>
          <AlertDialogAction
            disabled={isPending}
            onClick={(e) => {
              e.preventDefault();
              if (order && !isPending) onConfirm(order);
            }}
          >
            {isPending ? 'Завершение...' : 'Завершить продажу'}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
};

interface DeleteOrderDialogProps {
  order: Order | null;
  isOpen: boolean;
  onClose: () => void;
  onConfirm: (order: Order) => void;
  isPending?: boolean;
  error?: string | null;
}

export const DeleteOrderDialog: React.FC<DeleteOrderDialogProps> = ({
  order,
  isOpen,
  onClose,
  onConfirm,
  isPending = false,
  error = null,
}) => {
  return (
    <AlertDialog open={isOpen} onOpenChange={(open) => !open && !isPending && onClose()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Отменить и удалить заказ #{order?.id}?</AlertDialogTitle>
          <AlertDialogDescription>
            Заказ #{order?.id} ({order?.buyer_number}) будет удалён из активных заказов, а запчасти останутся на складе.
          </AlertDialogDescription>
        </AlertDialogHeader>
        {error && (
          <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
            {error}
          </div>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel disabled={isPending}>Назад</AlertDialogCancel>
          <AlertDialogAction
            disabled={isPending}
            onClick={(e) => {
              e.preventDefault();
              if (order && !isPending) onConfirm(order);
            }}
            className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
          >
            {isPending ? 'Удаление...' : 'Удалить заказ'}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
};
