import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_lucide/flutter_lucide.dart';
import 'package:webview_flutter/webview_flutter.dart';

import '../../../app/theme.dart';

/// Интерактивный экран входа в Drom.ru через встроенный WebView.
///
/// Пользователь самостоятельно вводит логин/пароль и при необходимости
/// проходит reCAPTCHA или 2FA, после чего приложение считывает cookie
/// (включая HttpOnly через Android CookieManager) и возвращает их вызывающему экрану.
class DromWebViewLoginPage extends StatefulWidget {
  const DromWebViewLoginPage({super.key});

  @override
  State<DromWebViewLoginPage> createState() => _DromWebViewLoginPageState();
}

class _DromWebViewLoginPageState extends State<DromWebViewLoginPage> {
  static const _deviceChannel = MethodChannel('com.avtoplaneta.app/device');
  static const _signUrl = 'https://my.drom.ru/sign';
  static const _cookieUrls = [
    'https://my.drom.ru',
    'https://baza.drom.ru',
    'https://drom.ru',
  ];
  static final _authCookieRegex = RegExp(
    r'(?:^|;\s*)(uid|login|boobs)=([^;\s]+)',
    caseSensitive: false,
  );

  late final WebViewController _controller;
  double _progress = 0;
  bool _isLoading = true;
  bool _isCapturing = false;
  bool _captured = false;
  String _currentUrl = _signUrl;

  @override
  void initState() {
    super.initState();
    _controller = WebViewController()
      ..setJavaScriptMode(JavaScriptMode.unrestricted)
      ..setNavigationDelegate(
        NavigationDelegate(
          onProgress: (progress) {
            if (!mounted) return;
            setState(() => _progress = progress / 100.0);
          },
          onPageStarted: (url) {
            if (!mounted) return;
            setState(() {
              _currentUrl = url;
              _isLoading = true;
            });
          },
          onPageFinished: (url) {
            if (!mounted) return;
            setState(() {
              _currentUrl = url;
              _isLoading = false;
            });
            if (_shouldAutoCapture(url)) {
              _tryCaptureSession(auto: true);
            }
          },
        ),
      )
      ..loadRequest(Uri.parse(_signUrl));
  }

  bool _shouldAutoCapture(String rawUrl) {
    final uri = Uri.tryParse(rawUrl);
    if (uri == null) return false;
    final host = uri.host.toLowerCase();
    final path = uri.path.toLowerCase();
    if (!host.endsWith('drom.ru')) return false;
    if (path.contains('/sign') || path.contains('/verify')) return false;
    return true;
  }

  Future<String> _readWebViewCookies() async {
    try {
      final nativeCookies = await _deviceChannel.invokeMethod<String>(
        'getWebViewCookies',
        {'urls': _cookieUrls},
      );
      if (nativeCookies != null && nativeCookies.trim().isNotEmpty) {
        return nativeCookies.trim();
      }
    } on MissingPluginException {
      // Fallback на document.cookie для платформ без нативного обработчика.
    } catch (_) {
      // Попробуем JS fallback ниже.
    }

    try {
      final raw = await _controller.runJavaScriptReturningResult('document.cookie');
      if (raw is String) {
        final trimmed = raw.trim();
        if (trimmed.startsWith('"') && trimmed.endsWith('"')) {
          final decoded = jsonDecode(trimmed);
          if (decoded is String) return decoded.trim();
        }
        return trimmed;
      }
      return raw.toString().trim();
    } catch (_) {
      return '';
    }
  }

  Future<void> _tryCaptureSession({required bool auto}) async {
    if (_captured || _isCapturing) return;
    _isCapturing = true;

    try {
      final cookieHeader = await _readWebViewCookies();
      final hasAuth = _authCookieRegex.hasMatch(cookieHeader);

      if (hasAuth) {
        if (!mounted || _captured) return;
        _captured = true;
        Navigator.of(context).pop(cookieHeader);
        return;
      }

      if (!auto && mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text('Вход ещё не завершён. Войдите в аккаунт Drom на странице и повторите.'),
          ),
        );
      }
    } finally {
      _isCapturing = false;
    }
  }

  Future<void> _clearCookiesAndReload() async {
    try {
      await _deviceChannel.invokeMethod('clearWebViewCookies');
    } on MissingPluginException {
      await WebViewCookieManager().clearCookies();
    } catch (_) {
      await WebViewCookieManager().clearCookies();
    }
    if (!mounted) return;
    await _controller.loadRequest(Uri.parse(_signUrl));
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppTheme.surfaceColor,
      appBar: AppBar(
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('Вход в Drom.ru', style: TextStyle(fontSize: 16)),
            Text(
              _currentUrl,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontSize: 11, color: AppTheme.mutedColor),
            ),
          ],
        ),
        actions: [
          IconButton(
            tooltip: 'Обновить',
            icon: const Icon(LucideIcons.refresh_cw, size: 18),
            onPressed: () => _controller.reload(),
          ),
          IconButton(
            tooltip: 'Сбросить куки',
            icon: const Icon(LucideIcons.trash, size: 18),
            onPressed: _clearCookiesAndReload,
          ),
          TextButton.icon(
            onPressed: () => _tryCaptureSession(auto: false),
            icon: const Icon(LucideIcons.check, size: 16),
            label: const Text('Сохранить'),
          ),
        ],
      ),
      body: Column(
        children: [
          if (_isLoading && _progress < 1.0)
            LinearProgressIndicator(value: _progress > 0 ? _progress : null),
          Container(
            width: double.infinity,
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
            color: AppTheme.cardColor,
            child: const Text(
              'Войдите в свой аккаунт Drom. После входа в кабинет сессия сохранится автоматически (или нажмите «Сохранить»).',
              style: TextStyle(fontSize: 12, color: AppTheme.mutedColor),
            ),
          ),
          Expanded(
            child: WebViewWidget(controller: _controller),
          ),
        ],
      ),
    );
  }
}
