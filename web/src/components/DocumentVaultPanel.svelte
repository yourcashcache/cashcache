<script lang="ts">
  import { onMount } from 'svelte';
  import { Download, FileText, Lock, Trash2, Upload } from '@lucide/svelte';
  import { api } from '../lib/api';
  import type { DocumentMeta } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    entityType,
    entityID,
    title = 'Encrypted Document Vault'
  }: {
    entityType: 'transaction' | 'account' | 'mortgage' | 'general';
    entityID: string;
    title?: string;
  } = $props();

  let docs = $state<DocumentMeta[]>([]);
  let loading = $state(true);
  let uploading = $state(false);
  let error = $state('');
  let fileInput = $state<HTMLInputElement | null>(null);

  function formatBytes(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const res = await api.listDocuments(entityType, entityID);
      docs = res.documents ?? [];
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load documents';
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    void load();
  });

  async function handleFileChange(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    uploading = true;
    error = '';
    try {
      await api.uploadDocument({ entity_type: entityType, entity_id: entityID, file });
      ui.toast.success(`Encrypted & attached ${file.name}`);
      input.value = '';
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Upload failed';
    } finally {
      uploading = false;
    }
  }

  async function handleDelete(doc: DocumentMeta) {
    const ok = await ui.confirmDialog({
      title: 'Delete encrypted document',
      message: `Permanently delete "${doc.filename}" from your encrypted vault?`,
      confirmLabel: 'Delete',
      destructive: true
    });
    if (!ok) return;
    try {
      await api.deleteDocument(doc.id);
      docs = docs.filter((d) => d.id !== doc.id);
      ui.toast.success('Document deleted');
    } catch (err) {
      error = err instanceof Error ? err.message : 'Delete failed';
    }
  }
</script>

<div class="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5 text-xs">
  <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
    <div class="flex items-center gap-1.5 font-semibold text-slate-200">
      <Lock class="h-3.5 w-3.5 text-emerald-400" />
      <span>{title}</span>
    </div>
    <label class="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-slate-200 hover:bg-slate-800">
      <Upload class="h-3 w-3" />
      <span>{uploading ? 'Encrypting…' : 'Attach File'}</span>
      <input
        bind:this={fileInput}
        type="file"
        class="sr-only"
        accept=".pdf,.png,.jpg,.jpeg,.webp,.csv,.txt,.json"
        aria-label="Upload document to {title}"
        disabled={uploading}
        onchange={handleFileChange}
      />
    </label>
  </div>
  <p class="mb-2 text-[10px] text-slate-500">
    AES-256-GCM encrypted at rest with your personal DEK (PDF, PNG, JPG, WEBP, CSV, TXT, max 10 MB).
  </p>

  {#if error}
    <p class="mb-2 text-[11px] text-rose-300">{error}</p>
  {/if}

  {#if loading}
    <p class="py-2 text-[11px] text-slate-500">Loading attachments…</p>
  {:else if docs.length === 0}
    <p class="py-1 text-[11px] text-slate-500">No documents attached yet.</p>
  {:else}
    <div class="divide-y divide-slate-800/70">
      {#each docs as doc (doc.id)}
        <div class="flex items-center justify-between gap-2 py-2">
          <div class="flex min-w-0 items-center gap-2">
            <FileText class="h-3.5 w-3.5 shrink-0 text-slate-400" />
            <div class="min-w-0">
              <div class="truncate font-medium text-slate-200">{doc.filename}</div>
              <div class="text-[10px] text-slate-500 tabular-nums">{formatBytes(doc.size_bytes)} · {doc.created_at.slice(0, 10)}</div>
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-1">
            <a
              href={api.documentDownloadUrl(doc.id)}
              class="rounded p-1 text-emerald-400 hover:bg-emerald-500/10"
              title="Download decrypted file"
            >
              <Download class="h-3.5 w-3.5" />
            </a>
            <button
              type="button"
              onclick={() => handleDelete(doc)}
              class="rounded p-1 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400"
              title="Delete document"
            >
              <Trash2 class="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>
