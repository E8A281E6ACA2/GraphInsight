import React, { useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  Alert,
  Box,
  Chip,
  CircularProgress,
  IconButton,
  Paper,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import { Send as SendIcon } from '@mui/icons-material';
import { useBranding } from '../../contexts/BrandingContext';
import { resolveBrandAssetUrl } from '../../services/brandingUtils';
import { developerPortalService } from '../../services/developerPortalService';
import type { EmbedChatCitation, EmbedChatTurn, PublicEmbedConfig } from '../../services/developerPortalUtils';

interface ChatMessage extends EmbedChatTurn {
  citations?: EmbedChatCitation[];
}

export const EmbedChatWidget: React.FC = () => {
  const { widgetUid = '' } = useParams<{ widgetUid: string }>();
  const [config, setConfig] = useState<PublicEmbedConfig | null>(null);
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [question, setQuestion] = useState('');
  const [sending, setSending] = useState(false);
  const { branding } = useBranding();

  useEffect(() => {
    let cancelled = false;
    const load = async () => {
      if (!widgetUid) {
        setErrorMsg('缺少嵌入组件标识');
        setLoading(false);
        return;
      }
      setLoading(true);
      setErrorMsg(null);
      try {
        const cfg = await developerPortalService.getPublicWidgetConfig(widgetUid);
        if (!cancelled) {
          setConfig(cfg);
          if (cfg.welcome_message) {
            setMessages([{ role: 'assistant', content: cfg.welcome_message }]);
          }
        }
      } catch {
        if (!cancelled) {
          setErrorMsg('组件未启用或当前来源不在允许列表中');
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    };
    void load();
    return () => {
      cancelled = true;
    };
  }, [widgetUid]);

  const handleSend = async () => {
    const trimmed = question.trim();
    if (!trimmed || sending || !widgetUid) return;
    const history: EmbedChatTurn[] = messages.map(({ role, content }) => ({ role, content }));
    setMessages((prev) => [...prev, { role: 'user', content: trimmed }]);
    setQuestion('');
    setSending(true);
    setErrorMsg(null);
    try {
      const resp = await developerPortalService.postPublicWidgetChat(widgetUid, {
        question: trimmed,
        conversation_history: history,
      });
      const answer = resp.answer || resp.final_answer || '暂未检索到明确答案';
      const citations = resp.citations || resp.sources || [];
      setMessages((prev) => [...prev, { role: 'assistant', content: answer, citations }]);
    } catch {
      setErrorMsg('问答请求失败，请稍后重试');
    } finally {
      setSending(false);
    }
  };

  const isDark = config?.theme_mode === 'dark';
  const accent = config?.primary_color || branding.primary_color || '#0F5132';
  const customLogo = resolveBrandAssetUrl(branding.logo_url, '');
  const brandDisplayName = branding.brand_name || 'GraphInsight';

  return (
    <Box
      sx={{
        minHeight: '100vh',
        display: 'flex',
        flexDirection: 'column',
        bgcolor: isDark ? '#0f172a' : '#f8fafc',
        color: isDark ? '#f8fafc' : '#0f172a',
      }}
    >
      <Box
        sx={{
          px: 2.5,
          py: 1.75,
          bgcolor: accent,
          color: '#ffffff',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
        }}
      >
        <Stack direction="row" spacing={1} alignItems="center">
          {customLogo && (
            <Box
              component="img"
              src={customLogo}
              alt={brandDisplayName}
              sx={{ width: 24, height: 24, borderRadius: 1, objectFit: 'contain', bgcolor: 'rgba(255,255,255,0.9)', p: 0.25 }}
            />
          )}
          <Typography variant="subtitle1" fontWeight={700}>
            {config?.title || `${brandDisplayName} 智能问答`}
          </Typography>
        </Stack>
        <Chip size="small" label="Knowledge QA" sx={{ bgcolor: 'rgba(255,255,255,0.2)', color: '#fff' }} />
      </Box>

      <Box sx={{ flex: 1, overflowY: 'auto', p: 2 }}>
        {loading ? (
          <Stack alignItems="center" justifyContent="center" sx={{ py: 8 }}>
            <CircularProgress size={28} />
          </Stack>
        ) : (
          <Stack spacing={1.5}>
            {errorMsg && <Alert severity="error">{errorMsg}</Alert>}
            {messages.map((msg, idx) => (
              <Paper
                key={idx}
                elevation={0}
                sx={{
                  p: 1.5,
                  maxWidth: '88%',
                  alignSelf: msg.role === 'user' ? 'flex-end' : 'flex-start',
                  bgcolor: msg.role === 'user' ? accent : isDark ? '#1e293b' : '#ffffff',
                  color: msg.role === 'user' ? '#ffffff' : isDark ? '#f8fafc' : '#0f172a',
                  border: msg.role === 'user' ? 'none' : '1px solid rgba(148, 163, 184, 0.25)',
                  borderRadius: 2,
                }}
              >
                <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>
                  {msg.content}
                </Typography>
                {msg.citations && msg.citations.length > 0 && (
                  <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap mt={1}>
                    {msg.citations.map((c, cIdx) => (
                      <Chip
                        key={cIdx}
                        size="small"
                        label={c.title || c.source || `参考 ${cIdx + 1}`}
                        variant="outlined"
                      />
                    ))}
                  </Stack>
                )}
              </Paper>
            ))}
          </Stack>
        )}
      </Box>

      <Box
        component="form"
        onSubmit={(e) => {
          e.preventDefault();
          void handleSend();
        }}
        sx={{
          p: 1.5,
          borderTop: '1px solid rgba(148, 163, 184, 0.25)',
          bgcolor: isDark ? '#1e293b' : '#ffffff',
          display: 'flex',
          gap: 1,
          alignItems: 'center',
        }}
      >
        <TextField
          fullWidth
          size="small"
          placeholder="输入您的问题..."
          value={question}
          onChange={(e) => setQuestion(e.target.value)}
          disabled={loading || sending || Boolean(!config?.is_enabled)}
        />
        <IconButton
          type="submit"
          disabled={loading || sending || !question.trim() || Boolean(!config?.is_enabled)}
          sx={{ color: accent }}
        >
          {sending ? <CircularProgress size={20} /> : <SendIcon />}
        </IconButton>
      </Box>
      {!branding.hide_powered_by && (
        <Typography
          variant="caption"
          align="center"
          sx={{ py: 0.5, bgcolor: isDark ? '#1e293b' : '#ffffff', color: 'text.secondary', borderTop: '1px solid rgba(148, 163, 184, 0.15)' }}
        >
          {branding.footer_copyright || `Powered by ${brandDisplayName}`}
        </Typography>
      )}
    </Box>
  );
};

export default EmbedChatWidget;
