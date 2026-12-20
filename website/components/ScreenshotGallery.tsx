import Image from 'next/image';
import gallery from '../lib/screenshot-gallery.json';

export default function ScreenshotGallery() {
  return <section className="section tint" id="screenshots"><div className="wrap">
    <h2>Application screens</h2>
    <p>Captured on a disposable test installation with synthetic data. Screens show the prototype, not clinical use.</p>
    <p>Captured {gallery.date} from an earlier uncommitted candidate based on {gallery.baseCommit}; tracked diff SHA-256 {gallery.candidateDiffSha256}. These screens do not reflect subsequent changes.</p>
    <div>{gallery.images.map(image => <figure key={image.file}>
      <Image src={`/screenshots/${image.file}`} width={image.width} height={image.height} alt={image.alt} style={{maxWidth:'100%',height:'auto'}} />
      <figcaption>{image.label}</figcaption>
    </figure>)}</div>
  </div></section>;
}
