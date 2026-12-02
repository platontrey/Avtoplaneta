/*
 * Copyright (c) 2025-2026 Avtoplaneta. All rights reserved.
 */

import React from 'react';
import operatorMd from '../../docs/operator-instructions.md?raw';
import managerMd from '../../docs/manager-instructions.md?raw';
import archMd from '../../docs/ARCHITECTURE.md?raw';
export { archMd };
import decisionsMd from '../../docs/DECISIONS.md?raw';
import codeMapMd from '../../docs/CODE_MAP.md?raw';
import ordersBizMd from '../../docs/ORDERS_BUSINESS_LOGIC.md?raw';
import traefikMd from '../../docs/TRAEFIK-README.md?raw';
import monitoringMd from '../../docs/MONITORING-README.md?raw';
import mobileMd from '../../docs/mobile-README.md?raw';
import frontendMd from '../../docs/frontend-README.md?raw';
import migrationMd from '../../docs/migration-README.md?raw';
import rootReadmeMd from '../../docs/root-README.md?raw';

import {
  Package,
  ShoppingCart,
  Server,
  Shield,
  Activity,
  Smartphone,
  Code2,
  Database,
  BookOpen,
  FileCheck2,
  ClipboardList,
  Layers,
} from 'lucide-react';

export interface RepoDocument {
  id: string;
  title: string;
  category: 'Инструкции персонала' | 'Архитектура и бэкенд' | 'Инфраструктура и DevOps' | 'Клиенты и приложения' | 'Общие сведения';
  filePath: string;
  icon: React.ElementType;
  summary: string;
  badge: string;
  content: string;
}

export const REPO_DOCS: RepoDocument[] = [
  {
    id: 'operator',
    title: 'Инструкция оператора склада',
    category: 'Инструкции персонала',
    filePath: 'operator-instructions.md',
    icon: Package,
    summary: 'Приемка деталей, фотографирование, складская адресация, оформление дефектных ведомостей.',
    badge: 'Оператор',
    content: operatorMd,
  },
  {
    id: 'manager',
    title: 'Инструкция менеджера по продажам',
    category: 'Инструкции персонала',
    filePath: 'manager-instructions.md',
    icon: ShoppingCart,
    summary: 'Работа с заказами, цветовые статусы, списание деталей со склада, CRM клиенты и ТК.',
    badge: 'Менеджер',
    content: managerMd,
  },
  {
    id: 'architecture',
    title: 'Архитектура микросервисов бэкенда',
    category: 'Архитектура и бэкенд',
    filePath: 'backend/ARCHITECTURE.md',
    icon: Server,
    summary: 'Архитектура сервисов (Auth, Parts, Orders, Messaging, Export), gRPC, Traefik, PostgreSQL, Redis Streams, Elasticsearch.',
    badge: 'Бэкенд',
    content: archMd,
  },
  {
    id: 'decisions',
    title: 'Журнал архитектурных решений (ADR)',
    category: 'Архитектура и бэкенд',
    filePath: 'docs/DECISIONS.md',
    icon: FileCheck2,
    summary: 'Реестр реализованных паттернов: CompleteOrder Outbox, processed_order_earnings, avtolint, token_version, reconcile.',
    badge: 'ADR',
    content: decisionsMd,
  },
  {
    id: 'code-map',
    title: 'Карта паттернов и маршрутов (Auto)',
    category: 'Архитектура и бэкенд',
    filePath: 'docs/CODE_MAP.md',
    icon: Layers,
    summary: 'Автогенерируемая карта: где именно в коде применяются паттерны backend/pkg/*, SQL/frontend-подходы и маршруты Traefik.',
    badge: 'Auto',
    content: codeMapMd,
  },
  {
    id: 'orders-business-logic',
    title: 'Бизнес-логика системы заказов',
    category: 'Архитектура и бэкенд',
    filePath: 'ORDERS_BUSINESS_LOGIC.md',
    icon: ClipboardList,
    summary: 'Ролевая модель RBAC, трёхмерные статусы заказов, гарантированное списание остатков и возвраты.',
    badge: 'Заказы',
    content: ordersBizMd,
  },
  {
    id: 'traefik',
    title: 'Traefik Ingress, TLS и ForwardAuth',
    category: 'Инфраструктура и DevOps',
    filePath: 'TRAEFIK-README.md',
    icon: Shield,
    summary: 'Маршрутизация HTTP/HTTPS трафика, method+priority правила, LAN ForwardAuth и SSL Let\'s Encrypt.',
    badge: 'DevOps',
    content: traefikMd,
  },
  {
    id: 'monitoring',
    title: 'Мониторинг и наблюдаемость (Observability)',
    category: 'Инфраструктура и DevOps',
    filePath: 'MONITORING-README.md',
    icon: Activity,
    summary: 'Prometheus, Alertmanager, Grafana, Tempo 3.0 (OTLP), Loki/Promtail, cAdvisor и Node Exporter.',
    badge: 'DevOps',
    content: monitoringMd,
  },
  {
    id: 'mobile',
    title: 'Мобильное приложение (Flutter)',
    category: 'Клиенты и приложения',
    filePath: 'AvtoplanetaApp/README.md',
    icon: Smartphone,
    summary: 'Клиент для Android и iOS: кроссплатформенная сборка, переменные окружения, работа со складом и Google Auth.',
    badge: 'Mobile',
    content: mobileMd,
  },
  {
    id: 'frontend',
    title: 'Веб-клиент (React + TypeScript)',
    category: 'Клиенты и приложения',
    filePath: 'frontend/README.md',
    icon: Code2,
    summary: 'SPA клиент, Vite, PWA, Tailwind CSS v4, TanStack Query, Radix UI и ролевые экраны.',
    badge: 'Frontend',
    content: frontendMd,
  },
  {
    id: 'migration',
    title: 'Миграция каталога JoomShopping',
    category: 'Архитектура и бэкенд',
    filePath: 'scripts/migration/README.md',
    icon: Database,
    summary: 'Скрипты импорта товаров из legacy MySQL Joomla/JoomShopping в PostgreSQL склада.',
    badge: 'База данных',
    content: migrationMd,
  },
  {
    id: 'root-readme',
    title: 'Главный обзор проекта Avtoplaneta',
    category: 'Общие сведения',
    filePath: 'README.md',
    icon: BookOpen,
    summary: 'Обзор всей экосистемы проекта, Docker Compose запуск одной командой и порты сервисов.',
    badge: 'Обзор',
    content: rootReadmeMd,
  },
];
