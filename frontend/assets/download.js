const partSize = 4 * 1024 * 1024;
const memoryLimit = 64 * 1024 * 1024;
const canSaveToDisk = typeof window.showSaveFilePicker === 'function';

export function canDownloadInParts(size) {
  return size > partSize && (canSaveToDisk || size <= memoryLimit);
}

export async function downloadInParts(item, controller, onProgress, onCommit) {
  const { signal } = controller;
  let writer;
  try {
    // Open the picker before network requests so it can use the click's transient activation.
    if (canSaveToDisk) {
      const handle = await window.showSaveFilePicker({ suggestedName: item.name });
      signal.throwIfAborted();
      writer = await handle.createWritable();
    }

    const head = await fetch(item.download, { method: 'HEAD', signal, cache: 'no-store' });
    const length = head.headers.get('Content-Length');
    const size = Number(length);
    const etag = head.headers.get('ETag');
    if (!head.ok || length === null || !Number.isSafeInteger(size) || size < 0 ||
        !etag || etag.startsWith('W/') || head.headers.get('Accept-Ranges') !== 'bytes') {
      throw new Error('The server did not provide the file information needed for a parallel download.');
    }
    if (!writer && size > memoryLimit) {
      throw new Error('This file is too large for a parallel download in this browser.');
    }

    const partCount = Math.ceil(size / partSize);
    const parts = writer ? null : new Array(partCount);
    let nextPart = 0;
    let received = 0;
    let failure;
    onProgress(0, size);

    async function worker() {
      try {
        while (nextPart < partCount) {
          signal.throwIfAborted();
          const index = nextPart++;
          const start = index * partSize;
          const end = Math.min(start + partSize, size) - 1;
          const response = await fetch(item.download, {
            signal,
            cache: 'no-store',
            headers: { Range: `bytes=${start}-${end}`, 'If-Match': etag },
          });
          if (response.status !== 206 || response.headers.get('ETag') !== etag ||
              response.headers.get('Content-Range') !== `bytes ${start}-${end}/${size}`) {
            await response.body?.cancel();
            throw new Error(response.status === 412 ? 'The file changed during the download.' : 'The server returned an unexpected file range.');
          }
          const data = await response.arrayBuffer();
          if (data.byteLength !== end - start + 1) {
            throw new Error('A file range ended before all its bytes arrived.');
          }
          signal.throwIfAborted();
          if (writer) await writer.write({ type: 'write', position: start, data });
          else parts[index] = data;
          received += data.byteLength;
          onProgress(received, size);
        }
      } catch (error) {
        if (!signal.aborted) {
          failure = error;
          controller.abort();
        }
      }
    }

    await Promise.all(Array.from({ length: Math.min(4, partCount) }, worker));
    if (failure) throw failure;
    signal.throwIfAborted();
    const current = await fetch(item.download, {
      method: 'HEAD',
      signal,
      cache: 'no-store',
      headers: { 'If-Match': etag },
    });
    if (!current.ok || current.headers.get('ETag') !== etag || current.headers.get('Content-Length') !== length) {
      throw new Error('The file changed during the download.');
    }
    signal.throwIfAborted();
    onCommit();
    if (writer) {
      await writer.close();
      writer = undefined;
    } else {
      saveBlob(item.name, new Blob(parts, { type: 'application/octet-stream' }));
    }
  } finally {
    if (writer) await writer.abort().catch(() => {});
  }
}

function saveBlob(name, blob) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = name;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}
