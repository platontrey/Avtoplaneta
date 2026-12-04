/*
* Copyright (c) 2025 Avtoplaneta. All rights reserved.
*/

import { useState, useEffect, useRef } from 'react';
import { MessageCircle, RefreshCw, Settings, ArrowLeft, ExternalLink, Tag, KeyRound } from 'lucide-react';
import type { Conversation, DromDialog, DromMessage } from '../features/messaging/types';
import { useAuth } from '../features/auth/hooks/useAuth';
import { messagingApi } from '../features/messaging/api/messagingApi';
import ChatList from './ChatList';
import ChatWindow from './ChatWindow';
import CreateChatDialog from './CreateChatDialog';
import ChatSettings, { type ChatSettingsData } from './ChatSettings';
import DromAuthDialog from './DromAuthDialog';
import { Button } from './ui/button';
import { Input } from './ui/input';
import { sanitizeHtml } from '@/lib/security';

export default function MessagesPage() {
    const { user: currentUser, isLoading } = useAuth();
    const [activeTab, setActiveTab] = useState<'messages' | 'drom' | 'settings'>('messages');
    const [selectedConversation, setSelectedConversation] = useState<Conversation | null>(null);
    const [isCreateChatOpen, setIsCreateChatOpen] = useState(false);
    const [isDromAuthOpen, setIsDromAuthOpen] = useState(false);
    const [chatSettings, setChatSettings] = useState<ChatSettingsData>({
      enableAutoRefresh: true,
      refreshInterval: 30,
      enableNotifications: true,
    });

   // Drom state
   const [selectedDromDialog, setSelectedDromDialog] = useState<DromDialog | null>(null);
   const [dromMessageInput, setDromMessageInput] = useState('');
   const [dromDialogs, setDromDialogs] = useState<DromDialog[]>([]);
   const [dromMessages, setDromMessages] = useState<DromMessage[]>([]);
   const [dromDialogsLoading, setDromDialogsLoading] = useState(true);
   const [dromMessagesLoading, setDromMessagesLoading] = useState(false);
   const [dromSending, setDromSending] = useState(false);
   const [dromFetching, setDromFetching] = useState(false);
   const [hasNewDromMessages, setHasNewDromMessages] = useState(false);
   const [previousMessageCount, setPreviousMessageCount] = useState(0);
   const [mobileShowChat, setMobileShowChat] = useState(false);
   const activeDromDialogIdRef = useRef<string | null>(null);

  const handleSelectConversation = (conversation: Conversation) => {
    setSelectedConversation(conversation);
    setMobileShowChat(true);
  };

  const handleCloseChat = () => {
    setSelectedConversation(null);
    setMobileShowChat(false);
  };

  const handleCreateNewChat = () => {
    setIsCreateChatOpen(true);
  };

  const handleCreateChatSuccess = (conversation: Conversation) => {
    setSelectedConversation(conversation);
  };

  const handleUpdateConversation = (conversation: Conversation) => {
    // If the updated conversation is currently selected, update it
    if (selectedConversation?.id === conversation.id) {
      setSelectedConversation(conversation);
    }
  };

  const handleDeleteConversation = (conversationId: number) => {
    // If the deleted conversation is currently selected, close it
    if (selectedConversation?.id === conversationId) {
      setSelectedConversation(null);
    }
  };

  // Drom functions
  useEffect(() => {
    if (activeTab === 'drom') {
      loadDromDialogs();
    }
  }, [activeTab]);

  useEffect(() => {
    const dialogId = selectedDromDialog?.dialog_id;
    activeDromDialogIdRef.current = dialogId || null;
    if (activeTab === 'drom' && dialogId) {
      loadDromMessages(dialogId, false);
    } else if (activeTab === 'drom' && !dialogId) {
      setDromMessages([]);
    }
  }, [selectedDromDialog?.dialog_id, activeTab]);

  const loadDromDialogs = async (isBackground = false) => {
    if (!isBackground) {
      setDromDialogsLoading(true);
    }
    try {
      const data = await messagingApi.getDromDialogs();
      setDromDialogs(data);
      if (data.some((d: DromDialog) => d.is_unread)) {
        setHasNewDromMessages(true);
      }
    } catch (error) {
      console.error('Failed to load Drom dialogs:', error);
    } finally {
      if (!isBackground) {
        setDromDialogsLoading(false);
      }
    }
  };

  const loadDromMessages = async (dialogId: string, isBackground = false) => {
    if (!dialogId) return;
    if (!isBackground) {
      setDromMessagesLoading(true);
    }
    try {
      const res = await messagingApi.getDromMessages(dialogId);
      // Guard against race conditions when clicking between multiple dialogs
      if (activeDromDialogIdRef.current !== dialogId) {
        return;
      }
      const msgs = res.messages || [];
      if (msgs.length > previousMessageCount) {
        setHasNewDromMessages(true);
      }
      setPreviousMessageCount(msgs.length);
      setDromMessages(msgs);
      if (res.dialog) {
        setSelectedDromDialog((prev) => {
          if (!prev || prev.dialog_id !== dialogId) return prev;
          return { ...prev, ...res.dialog };
        });
        setDromDialogs((prev) =>
          prev.map((d) => (d.dialog_id === dialogId ? { ...d, ...res.dialog } : d))
        );
      }
    } catch (error) {
      if (activeDromDialogIdRef.current === dialogId) {
        console.error('Failed to load Drom messages:', error);
      }
    } finally {
      if (!isBackground && activeDromDialogIdRef.current === dialogId) {
        setDromMessagesLoading(false);
      }
    }
  };

  const handleSelectDromDialog = (dialog: DromDialog) => {
    if (selectedDromDialog?.dialog_id === dialog.dialog_id) return;
    activeDromDialogIdRef.current = dialog.dialog_id;
    setSelectedDromDialog(dialog);
    setDromMessages([]);
    setMobileShowChat(true);
    setHasNewDromMessages(false);
  };

  const handleSendDromMessage = async () => {
    const trimmed = dromMessageInput.trim();
    if (!selectedDromDialog || !trimmed) return;
    setDromSending(true);
    try {
      const cleanContent = sanitizeHtml(trimmed, 'COMMENT');
      await messagingApi.sendDromMessage(selectedDromDialog.dialog_id, cleanContent);
      setDromMessageInput('');
      setHasNewDromMessages(false);
      await loadDromMessages(selectedDromDialog.dialog_id, true);
    } catch (error) {
      console.error('Failed to send Drom message:', error);
    } finally {
      setDromSending(false);
    }
  };

  const handleFetchDromMessages = async () => {
    setDromFetching(true);
    try {
      await loadDromDialogs(false);
    } catch (error) {
      console.error('Failed to fetch Drom dialogs:', error);
    } finally {
      setDromFetching(false);
    }
  };

  const handleDeleteDromMessage = async (messageId: number) => {
    // Since Drom messages are from external service, we can only remove from local state
    setDromMessages(prev => prev.filter(msg => msg.id !== messageId));
  };

  const handleSettingsChange = (settings: ChatSettingsData) => {
    setChatSettings(settings);
  };

  // Polling for Drom updates
  useEffect(() => {
    if (activeTab !== 'drom' || !chatSettings.enableAutoRefresh) return;

    let interval: NodeJS.Timeout;

    if (selectedDromDialog?.dialog_id) {
      const currentId = selectedDromDialog.dialog_id;
      // Poll messages every 5 seconds when dialog is open without triggering loading skeletons
      interval = setInterval(async () => {
        try {
          await loadDromMessages(currentId, true);
        } catch (error) {
          console.error('Failed to poll Drom messages:', error);
        }
      }, 5000);
    } else {
      // Poll dialogs using settings interval when no dialog is selected
      interval = setInterval(async () => {
        try {
          await loadDromDialogs(true);
        } catch (error) {
          console.error('Failed to poll Drom dialogs:', error);
        }
      }, chatSettings.refreshInterval * 1000);
    }

    return () => {
      if (interval) clearInterval(interval);
    };
  }, [activeTab, selectedDromDialog?.dialog_id, chatSettings.enableAutoRefresh, chatSettings.refreshInterval]);

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-foreground"></div>
      </div>
    );
  }

  if (!currentUser) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <div className="text-center">
          <p className="text-red-500 mb-4">Необходимо авторизоваться</p>
          <a href="/login" className="px-4 py-2 bg-blue-600 text-white rounded hover:bg-blue-700">
            Войти
          </a>
        </div>
      </div>
    );
  }

  return (
    <div className="max-w-7xl mx-auto p-4 sm:p-6 lg:p-8">
      <div className="mb-6">
        <div className="flex items-center gap-3 mb-2">
          <MessageCircle className="w-8 h-8 text-primary" />
          <h1 className="text-3xl font-bold text-foreground">Сообщения</h1>
        </div>
        <p className="text-muted-foreground">
          Общайтесь с коллегами и управляйте чатами
        </p>
      </div>

      {/* Tabs */}
      <div className="flex border-b border-border mb-4">
        <button
          onClick={() => setActiveTab('messages')}
          className={`px-4 py-2 font-medium ${activeTab === 'messages' ? 'border-b-2 border-primary text-primary' : 'text-muted-foreground'}`}
        >
          Сообщения
        </button>
        <button
          onClick={() => {
            setActiveTab('drom');
            setHasNewDromMessages(false);
          }}
          className={`px-4 py-2 font-medium relative ${activeTab === 'drom' ? 'border-b-2 border-primary text-primary' : 'text-muted-foreground'}`}
        >
          Drom сообщения
          {hasNewDromMessages && (
            <div className="absolute -top-1 -right-1 w-3 h-3 bg-red-500 rounded-full"></div>
          )}
        </button>
        <button
          onClick={() => setActiveTab('settings')}
          className={`px-4 py-2 font-medium ${activeTab === 'settings' ? 'border-b-2 border-primary text-primary' : 'text-muted-foreground'}`}
        >
          <Settings className="w-4 h-4 inline mr-1" />
          Настройки
        </button>
      </div>

      <div className="bg-card rounded-lg border shadow-sm h-[calc(100vh-200px)] sm:h-[calc(100vh-220px)] overflow-hidden">
        <div className="flex h-full">
          {activeTab === 'messages' ? (
            <>
              {/* Sidebar — скрыт на мобильном когда открыт чат */}
              <div className={`${mobileShowChat ? 'hidden' : 'flex'} sm:flex flex-col w-full sm:w-1/3 border-r border-border`}>
                <ChatList
                  onSelectConversation={handleSelectConversation}
                  selectedConversationId={selectedConversation?.id}
                  onCreateNewChat={handleCreateNewChat}
                  currentUser={currentUser}
                  onUpdateConversation={handleUpdateConversation}
                  onDeleteConversation={handleDeleteConversation}
                />
              </div>

              {/* Chat window — скрыт на мобильном когда открыт список */}
              <div className={`${mobileShowChat ? 'flex' : 'hidden'} sm:flex flex-col flex-1`}>
                {selectedConversation ? (
                  <>
                    {/* Кнопка назад на мобильном */}
                    <div className="sm:hidden flex items-center gap-2 p-3 border-b border-border">
                      <Button variant="ghost" size="sm" onClick={handleCloseChat} className="p-1">
                        <ArrowLeft className="w-5 h-5" />
                      </Button>
                      <span className="font-medium text-sm truncate">{selectedConversation.title || `Чат #${selectedConversation.id}`}</span>
                    </div>
                    <div className="flex-1 overflow-hidden">
                      <ChatWindow
                        conversation={selectedConversation}
                        currentUser={currentUser}
                        onClose={handleCloseChat}
                      />
                    </div>
                  </>
                ) : (
                  <div className="hidden sm:flex items-center justify-center h-full text-muted-foreground">
                    <div className="text-center">
                      <MessageCircle className="w-16 h-16 mx-auto mb-4 opacity-50" />
                      <h3 className="text-lg font-medium mb-2">Выберите чат</h3>
                      <p>Выберите существующий чат или создайте новый</p>
                    </div>
                  </div>
                )}
              </div>
            </>
          ) : activeTab === 'drom' ? (
            <>
              {/* Drom Sidebar — скрыт на мобильном когда открыт диалог */}
              <div className={`${mobileShowChat ? 'hidden' : 'flex'} sm:flex flex-col w-full sm:w-1/3 border-r border-border`}>
                <div className="p-4 border-b border-border">
                  <div className="flex items-center justify-between">
                    <h3 className="font-medium">Drom диалоги</h3>
                    <div className="flex items-center gap-1.5">
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setIsDromAuthOpen(true)}
                        title="Авторизация на Drom.ru"
                        className="h-8 px-2 text-xs gap-1.5"
                      >
                        <KeyRound className="w-4 h-4 text-primary" />
                        <span className="hidden sm:inline">Аккаунт</span>
                      </Button>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={handleFetchDromMessages}
                        disabled={dromFetching}
                        title="Обновить список диалогов"
                        className="h-8 w-8 p-0"
                      >
                        <RefreshCw className={`w-4 h-4 ${dromFetching ? 'animate-spin' : ''}`} />
                      </Button>
                    </div>
                  </div>
                </div>
                <div className="flex-1 overflow-y-auto">
                  {dromDialogsLoading ? (
                    <div className="p-4 space-y-2">
                      {Array.from({ length: 5 }).map((_, i) => (
                        <div key={i} className="h-16 bg-muted rounded animate-pulse" />
                      ))}
                    </div>
                  ) : dromDialogs && dromDialogs.length > 0 ? (
                    dromDialogs.map((dialog: DromDialog) => (
                      <div
                        key={dialog.id || dialog.dialog_id}
                        className={`p-3 border-b border-border cursor-pointer transition-colors hover:bg-accent/50 ${
                          selectedDromDialog?.dialog_id === dialog.dialog_id ? 'bg-accent' : ''
                        }`}
                        onClick={() => handleSelectDromDialog(dialog)}
                      >
                        <div className="flex gap-2.5 items-start">
                          {dialog.part_photo_url ? (
                            <img
                              src={dialog.part_photo_url}
                              alt=""
                              className="w-11 h-11 rounded object-cover flex-shrink-0 border border-border"
                            />
                          ) : (
                            <div className="w-11 h-11 rounded bg-muted flex items-center justify-center flex-shrink-0 text-muted-foreground">
                              <MessageCircle className="w-5 h-5" />
                            </div>
                          )}
                          <div className="flex-1 min-w-0">
                            <div className="font-medium flex items-center justify-between text-sm">
                              <span className="truncate">{dialog.interlocutor}</span>
                              {dialog.is_unread && (
                                <div className="w-2 h-2 bg-red-500 rounded-full flex-shrink-0 ml-1" title="Новое сообщение"></div>
                              )}
                            </div>
                            {dialog.part_title && (
                              <div className="text-xs font-medium text-primary truncate mt-0.5" title={dialog.part_title}>
                                {dialog.part_title}
                              </div>
                            )}
                            <div className="text-xs text-muted-foreground truncate mt-0.5">
                              {dialog.last_message || 'Нет сообщений'}
                            </div>
                            {dialog.last_message_at && (
                              <div className="text-[11px] text-muted-foreground mt-0.5">
                                {dialog.last_message_at.includes('T')
                                  ? new Date(dialog.last_message_at).toLocaleString('ru-RU')
                                  : dialog.last_message_at}
                              </div>
                            )}
                          </div>
                        </div>
                      </div>
                    ))
                  ) : (
                    <div className="p-6 text-center text-muted-foreground flex flex-col items-center justify-center gap-3">
                      <KeyRound className="w-8 h-8 text-muted-foreground/50" />
                      <div>
                        <p className="font-medium text-foreground text-sm">Нет загруженных диалогов</p>
                        <p className="text-xs text-muted-foreground mt-1">Проверьте авторизацию на Drom.ru или обновите список сообщений</p>
                      </div>
                      <div className="flex flex-wrap gap-2 justify-center mt-1">
                        <Button variant="outline" size="sm" onClick={() => setIsDromAuthOpen(true)} className="gap-1.5 text-xs">
                          <KeyRound className="w-3.5 h-3.5 text-primary" />
                          Авторизация Drom
                        </Button>
                        <Button variant="default" size="sm" onClick={handleFetchDromMessages} disabled={dromFetching} className="gap-1.5 text-xs">
                          <RefreshCw className={`w-3.5 h-3.5 ${dromFetching ? 'animate-spin' : ''}`} />
                          Обновить
                        </Button>
                      </div>
                    </div>
                  )}
                </div>
              </div>

              {/* Drom Chat window */}
              <div className={`${mobileShowChat ? 'flex' : 'hidden'} sm:flex flex-col flex-1`}>
                {selectedDromDialog ? (
                  <>
                    <div className="p-3 border-b border-border flex flex-col sm:flex-row sm:items-center justify-between gap-2 bg-card">
                      <div className="flex items-center gap-2 min-w-0">
                        <Button variant="ghost" size="sm" className="sm:hidden p-1 h-8 w-8" onClick={() => { setSelectedDromDialog(null); setMobileShowChat(false); }}>
                          <ArrowLeft className="w-5 h-5" />
                        </Button>
                        <div className="min-w-0">
                          <div className="flex items-center gap-2">
                            <h3 className="font-medium text-base truncate">{selectedDromDialog.interlocutor}</h3>
                            {selectedDromDialog.user_rating && (
                              <span className="text-xs bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 font-semibold px-1.5 py-0.5 rounded">
                                {selectedDromDialog.user_rating}
                              </span>
                            )}
                            {selectedDromDialog.user_status && (
                              <span className="text-xs text-muted-foreground hidden sm:inline">
                                • {selectedDromDialog.user_status}
                              </span>
                            )}
                          </div>
                        </div>
                      </div>

                      {/* Part info block */}
                      {(selectedDromDialog.part_title || selectedDromDialog.part_url) && (
                        <div className="flex items-center gap-2 bg-muted/60 px-2.5 py-1.5 rounded-md border border-border text-xs max-w-full sm:max-w-md">
                          <Tag className="w-3.5 h-3.5 text-primary flex-shrink-0" />
                          <div className="truncate flex-1">
                            {selectedDromDialog.part_url ? (
                              <a
                                href={selectedDromDialog.part_url}
                                target="_blank"
                                rel="noopener noreferrer"
                                className="font-medium text-foreground hover:text-primary transition-colors hover:underline inline-flex items-center gap-1 truncate max-w-full"
                                title={selectedDromDialog.part_title || 'Перейти к детали на Drom.ru'}
                              >
                                <span className="truncate">{selectedDromDialog.part_title || 'Деталь на Дроме'}</span>
                                <ExternalLink className="w-3 h-3 flex-shrink-0 opacity-70" />
                              </a>
                            ) : (
                              <span className="font-medium text-foreground truncate">{selectedDromDialog.part_title}</span>
                            )}
                          </div>
                          {selectedDromDialog.part_price && (
                            <span className="font-semibold text-primary whitespace-nowrap pl-1 border-l border-border">
                              {selectedDromDialog.part_price}
                            </span>
                          )}
                        </div>
                      )}
                    </div>
                    <div className="flex-1 overflow-y-auto p-4 space-y-4">
                      {dromMessagesLoading ? (
                        <div className="space-y-2">
                          {Array.from({ length: 3 }).map((_, i) => (
                            <div key={i} className="h-12 bg-muted rounded animate-pulse" />
                          ))}
                        </div>
                      ) : dromMessages && dromMessages.length > 0 ? (
                        dromMessages.map((message: DromMessage) => (
                          <div
                            key={message.id}
                            className={`flex ${message.direction === 'outgoing' ? 'justify-end' : 'justify-start'}`}
                          >
                            <div
                              className={`group relative max-w-[80%] sm:max-w-xs px-3 py-2 rounded-lg text-sm ${
                                message.direction === 'outgoing'
                                  ? 'bg-primary text-primary-foreground'
                                  : 'bg-muted'
                              }`}
                            >
                              {message.direction === 'outgoing' && (
                                <button
                                  onClick={() => handleDeleteDromMessage(message.id)}
                                  className="absolute -top-2 -right-2 opacity-0 group-hover:opacity-100 transition-opacity bg-red-500 text-white rounded-full w-6 h-6 flex items-center justify-center text-xs hover:bg-red-600"
                                  title="Удалить сообщение"
                                >
                                  ×
                                </button>
                              )}
                              <div>{message.text}</div>
                              <div className="text-xs opacity-70 mt-1">
                                {message.time}
                              </div>
                            </div>
                          </div>
                        ))
                      ) : (
                        <div className="text-center text-muted-foreground">
                          Нет сообщений
                        </div>
                      )}
                    </div>
                    <div className="p-4 border-t border-border">
                      <div className="flex gap-2">
                        <Input
                          value={dromMessageInput}
                          onChange={(e) => setDromMessageInput(e.target.value)}
                          placeholder="Введите сообщение..."
                          onKeyPress={(e) => e.key === 'Enter' && handleSendDromMessage()}
                          disabled={dromSending}
                        />
                        <Button onClick={handleSendDromMessage} disabled={dromSending || !dromMessageInput.trim()}>
                          {dromSending ? 'Отправка...' : 'Отправить'}
                        </Button>
                      </div>
                    </div>
                  </>
                ) : (
                  <div className="hidden sm:flex items-center justify-center h-full text-muted-foreground">
                    <div className="text-center">
                      <MessageCircle className="w-16 h-16 mx-auto mb-4 opacity-50" />
                      <h3 className="text-lg font-medium mb-2">Выберите диалог</h3>
                      <p>Выберите диалог для просмотра сообщений</p>
                    </div>
                  </div>
                )}
              </div>
            </>
          ) : activeTab === 'settings' ? (
            <div className="w-full overflow-y-auto">
              <ChatSettings onSettingsChange={handleSettingsChange} />
            </div>
          ) : null}
        </div>
      </div>

      <CreateChatDialog
        isOpen={isCreateChatOpen}
        onClose={() => setIsCreateChatOpen(false)}
        onSuccess={handleCreateChatSuccess}
        currentUser={currentUser}
      />

      <DromAuthDialog
        isOpen={isDromAuthOpen}
        onClose={() => setIsDromAuthOpen(false)}
        onSuccess={() => {
          handleFetchDromMessages();
        }}
        onLogout={() => {
          activeDromDialogIdRef.current = null;
          setSelectedDromDialog(null);
          setDromDialogs([]);
          setDromMessages([]);
          setMobileShowChat(false);
        }}
      />
    </div>
  );
}