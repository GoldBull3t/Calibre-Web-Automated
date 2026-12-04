// Exporta sublinhados e notas de um livro para um ficheiro Markdown (.md).
export function exportAnnotationsMarkdown(bookTitle, format, annotations) {
  const title = (bookTitle || 'Livro').trim();
  const fmt = (format || 'EPUB').toUpperCase();
  const lines = [
    `# Notas e Sublinhados — ${title}`,
    ``,
    `- **Formato**: ${fmt}`,
    `- **Exportado em**: ${new Date().toLocaleString('pt-PT')}`,
    `- **Total**: ${annotations.length}`,
    ``,
    `---`,
    ``
  ];

  for (const ann of annotations) {
    const loc = (ann.location || '').startsWith('page:')
      ? `Página ${ann.location.replace('page:', '')}`
      : 'CFI';
    lines.push(`### ${loc}`);
    if (ann.text) {
      lines.push(`> ${ann.text.replace(/\n/g, '\n> ')}`);
    }
    if (ann.note) {
      lines.push(``);
      lines.push(`**Nota:** ${ann.note}`);
    }
    lines.push(``);
  }

  const blob = new Blob([lines.join('\n')], { type: 'text/markdown;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  const slug = title.toLowerCase().replace(/[^a-z0-9]+/gi, '-').replace(/^-|-$/g, '') || 'notas';
  a.href = url;
  a.download = `${slug}-notas.md`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

// Exporta sublinhados e notas de um livro em formato JSON.
export function exportAnnotationsJSON(bookTitle, format, annotations) {
  const title = (bookTitle || 'Livro').trim();
  const payload = {
    book_title: title,
    format: (format || 'EPUB').toUpperCase(),
    exported_at: new Date().toISOString(),
    total: annotations.length,
    annotations,
  };
  const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  const slug = title.toLowerCase().replace(/[^a-z0-9]+/gi, '-').replace(/^-|-$/g, '') || 'notas';
  a.href = url;
  a.download = `${slug}-notas.json`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}
