import { useEffect, useState } from 'react'
import { CloudUpload } from 'lucide-react'
import type { BackupConfig, BackupProvider, BackupStatus } from '@shared/types'
import { toast } from '../lib/toast'
import { Group, Row, Segmented, Switch } from './SettingsDialog'
import { Select } from './Select'

interface Props {
  backup: BackupConfig
  workspace?: string
  onChange(patch: Partial<BackupConfig>): void
  flush(): Promise<void>
}

const INTERVAL_OPTIONS = [
  { value: '0', label: '关闭定时备份' },
  { value: '5', label: '每 5 分钟' },
  { value: '15', label: '每 15 分钟' },
  { value: '30', label: '每 30 分钟' },
  { value: '60', label: '每 1 小时' },
  { value: '180', label: '每 3 小时' }
]

function formatTime(iso?: string): string {
  if (!iso) return '尚未备份'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString('zh-CN', { hour12: false })
}

export function BackupSettings({ backup, workspace, onChange, flush }: Props) {
  const [status, setStatus] = useState<BackupStatus>({ state: 'idle', uploaded: 0, deleted: 0, skipped: 0 })
  const [testing, setTesting] = useState(false)
  const [running, setRunning] = useState(false)

  useEffect(() => {
    window.markgo.backup.status().then((s) => s && setStatus(s))
    return window.markgo.backup.onStatus((s) => s && setStatus(s))
  }, [])

  const setS3 = (patch: Partial<BackupConfig['s3']>) => onChange({ s3: { ...backup.s3, ...patch } })
  const setWebdav = (patch: Partial<BackupConfig['webdav']>) => onChange({ webdav: { ...backup.webdav, ...patch } })
  const setGithub = (patch: Partial<BackupConfig['github']>) => onChange({ github: { ...backup.github, ...patch } })

  const testConnection = async () => {
    setTesting(true)
    await flush()
    const res = await window.markgo.backup.test()
    setTesting(false)
    if (res.ok) toast('备份目标连接成功', 'success')
    else toast(res.error || '连接失败', 'error', 8000)
  }

  const runNow = async () => {
    setRunning(true)
    await flush()
    const res = await window.markgo.backup.run()
    setRunning(false)
    if (res.ok) {
      if (res.uploaded === 0 && res.deleted === 0) toast('所有笔记均为最新，无需上传', 'info')
      else toast(`备份完成：上传 ${res.uploaded} 个文件${res.deleted ? `，删除 ${res.deleted} 个` : ''}`, 'success')
    } else {
      toast(res.error || '备份失败', 'error', 8000)
    }
  }

  const isBusy = running || status.state === 'running'

  const statusText = () => {
    if (isBusy) return '正在备份…'
    if (status.state === 'error' && status.lastError) return `上次失败：${status.lastError}`
    if (status.lastBackupAt) {
      const detail =
        status.uploaded || status.deleted
          ? `（上传 ${status.uploaded}${status.deleted ? `，删除 ${status.deleted}` : ''}）`
          : '（无变动）'
      return `上次备份：${formatTime(status.lastBackupAt)}${detail}`
    }
    return workspace ? `当前笔记库：${workspace}` : '请先在侧栏打开一个笔记文件夹'
  }

  return (
    <>
      <Group title="自动备份">
        <Row label="启用自动备份" desc="对当前打开的笔记库做增量备份，仅上传有变动的文件（含图片等资源）">
          <Switch checked={backup.enabled} onChange={(enabled) => onChange({ enabled })} />
        </Row>
        <Row label="保存后自动备份" desc="笔记保存、重命名或移动后等待约 10 秒防抖自动上传">
          <Switch checked={backup.autoOnSave} disabled={!backup.enabled} onChange={(autoOnSave) => onChange({ autoOnSave })} />
        </Row>
        <Row label="定时备份" desc="应用在后台运行时按固定间隔检查并增量备份">
          <Select
            value={String(backup.intervalMinutes)}
            options={INTERVAL_OPTIONS}
            onChange={(v) => onChange({ intervalMinutes: Number(v) || 0 })}
          />
        </Row>
        <Row label="同步删除远端文件" desc="开启后，本地删除的文件在下次备份时也会从远端移除（默认关闭以防误删）">
          <Switch checked={backup.syncDelete} onChange={(syncDelete) => onChange({ syncDelete })} />
        </Row>
        <Row label="备份状态" desc={statusText()}>
          <button className="btn" disabled={isBusy || !workspace} onClick={runNow}>
            <CloudUpload size={14} /> {isBusy ? '备份中…' : '立即备份'}
          </button>
        </Row>
      </Group>

      <Group title="存储目标">
        <Row label="存储方式">
          <Segmented<BackupProvider>
            value={backup.provider}
            options={[
              ['s3', 'S3 兼容'],
              ['webdav', 'WebDAV'],
              ['github', 'GitHub']
            ]}
            onChange={(provider) => onChange({ provider })}
          />
        </Row>

        {backup.provider === 's3' && (
          <>
            <Row label="Endpoint" desc="支持 AWS S3、Cloudflare R2、MinIO、阿里云 OSS 等；留空默认 AWS">
              <input
                className="set-input"
                value={backup.s3.endpoint}
                onChange={(e) => setS3({ endpoint: e.target.value.trim() })}
                placeholder="https://s3.amazonaws.com"
              />
            </Row>
            <Row label="Region" desc="Cloudflare R2 可填 auto">
              <input
                className="set-input"
                value={backup.s3.region}
                onChange={(e) => setS3({ region: e.target.value.trim() })}
                placeholder="us-east-1"
              />
            </Row>
            <Row label="Bucket">
              <input
                className="set-input"
                value={backup.s3.bucket}
                onChange={(e) => setS3({ bucket: e.target.value.trim() })}
                placeholder="my-notes-bucket"
              />
            </Row>
            <Row label="Access Key ID">
              <input
                className="set-input"
                value={backup.s3.accessKeyId}
                onChange={(e) => setS3({ accessKeyId: e.target.value.trim() })}
                placeholder="AKIA…"
              />
            </Row>
            <Row label="Secret Access Key" desc="加密保存在本机">
              <input
                className="set-input"
                type="password"
                value={backup.s3.secretAccessKey}
                onChange={(e) => setS3({ secretAccessKey: e.target.value.trim() })}
                placeholder="••••••••"
              />
            </Row>
            <Row label="远程目录前缀" desc="对象键前缀，留空则放在存储桶根目录">
              <input
                className="set-input"
                value={backup.s3.prefix}
                onChange={(e) => setS3({ prefix: e.target.value })}
                placeholder="markgo-backup"
              />
            </Row>
            <Row label="Path-Style 访问" desc="MinIO / R2 / 自建服务通常需开启；部分云厂商要求关闭">
              <Switch checked={backup.s3.forcePathStyle} onChange={(forcePathStyle) => setS3({ forcePathStyle })} />
            </Row>
          </>
        )}

        {backup.provider === 'webdav' && (
          <>
            <Row label="服务器地址" desc="如坚果云 https://dav.jianguoyun.com/dav/ 或 Nextcloud / Alist 地址">
              <input
                className="set-input"
                value={backup.webdav.url}
                onChange={(e) => setWebdav({ url: e.target.value.trim() })}
                placeholder="https://dav.jianguoyun.com/dav/"
              />
            </Row>
            <Row label="用户名">
              <input
                className="set-input"
                value={backup.webdav.username}
                onChange={(e) => setWebdav({ username: e.target.value.trim() })}
                placeholder="账号 / 邮箱"
              />
            </Row>
            <Row label="密码" desc="加密保存在本机（坚果云请使用应用专用密码）">
              <input
                className="set-input"
                type="password"
                value={backup.webdav.password}
                onChange={(e) => setWebdav({ password: e.target.value })}
                placeholder="••••••••"
              />
            </Row>
            <Row label="远程目录" desc="相对 WebDAV 根目录的子文件夹，不存在时自动创建">
              <input
                className="set-input"
                value={backup.webdav.remotePath}
                onChange={(e) => setWebdav({ remotePath: e.target.value })}
                placeholder="MarkGoBackup"
              />
            </Row>
          </>
        )}

        {backup.provider === 'github' && (
          <>
            <Row label="仓库" desc="建议使用私有仓库，格式为 owner/repo">
              <input
                className="set-input"
                value={backup.github.repo}
                onChange={(e) => setGithub({ repo: e.target.value.trim() })}
                placeholder="username/my-notes"
              />
            </Row>
            <Row label="分支">
              <input
                className="set-input"
                value={backup.github.branch}
                onChange={(e) => setGithub({ branch: e.target.value.trim() })}
                placeholder="main"
              />
            </Row>
            <Row label="Access Token" desc="加密保存在本机；需具备仓库 Contents 读写权限（Classic repo 或 Fine-grained）">
              <input
                className="set-input"
                type="password"
                value={backup.github.token}
                onChange={(e) => setGithub({ token: e.target.value.trim() })}
                placeholder="ghp_… / github_pat_…"
              />
            </Row>
            <Row label="远程目录" desc="仓库内子目录，留空则备份到仓库根目录">
              <input
                className="set-input"
                value={backup.github.remotePath}
                onChange={(e) => setGithub({ remotePath: e.target.value })}
                placeholder="notes"
              />
            </Row>
            <Row label="API 地址" desc="留空默认 https://api.github.com，可用于 GitHub Enterprise 或代理">
              <input
                className="set-input"
                value={backup.github.apiBaseUrl}
                onChange={(e) => setGithub({ apiBaseUrl: e.target.value.trim() })}
                placeholder="https://api.github.com"
              />
            </Row>
          </>
        )}

        <Row label="连接验证" desc="验证凭据与目标存储是否可正常访问">
          <button className="btn" disabled={testing} onClick={testConnection}>
            {testing ? '测试中…' : '测试连接'}
          </button>
        </Row>
      </Group>
      <p className="note">自动备份会跳过 .git、node_modules 及隐藏文件；GitHub 方式会将每次增量变动合并为单个提交。</p>
    </>
  )
}
