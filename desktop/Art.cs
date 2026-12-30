using System;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.IO;
using System.Windows.Forms;

static class Art {
    public static Color Hex(string s){ return ColorTranslator.FromHtml("#"+s); }
    public static GraphicsPath Box(Rectangle r,int radius){
        var p=new GraphicsPath(); int d=radius*2;
        p.AddArc(r.X,r.Y,d,d,180,90); p.AddArc(r.Right-d,r.Y,d,d,270,90);
        p.AddArc(r.Right-d,r.Bottom-d,d,d,0,90);p.AddArc(r.Left,r.Bottom-d,d,d,90,90);
        p.CloseFigure();return p;
    }
    public static void Fill(Graphics g,Color c,int x,int y,int w,int h,int radius){
        using(var p=Box(new Rectangle(x,y,w,h),radius))
        using(var b=new SolidBrush(c))g.FillPath(b,p);
    }
    public static void Logo(Graphics g){
        g.SmoothingMode=SmoothingMode.AntiAlias;
        Fill(g,Hex("2456EB"),0,0,64,64,17);
        using(var pen=new Pen(Color.White,6)){
            pen.StartCap=pen.EndCap=LineCap.Round;pen.LineJoin=LineJoin.Round;
            g.DrawLines(pen,new[]{new Point(14,26),new Point(23,17),new Point(49,17),new Point(49,28)});
            pen.Color=Hex("85F6D5");
            g.DrawLines(pen,new[]{new Point(50,38),new Point(41,47),new Point(15,47),new Point(15,36)});
        }
        Fill(g,Color.White,27,27,10,10,5);
    }
    public static void Main(){
        using(var image=new Bitmap(64,64)){
            using(var g=Graphics.FromImage(image))Logo(g);
            using(var file=File.Create("dist/app.ico"))Icon.FromHandle(image.GetHicon()).Save(file);
        }
    }
    public static void Scene(Graphics g){
        g.SmoothingMode=SmoothingMode.None;
        // Original pixel landscape in the right half of the banner.
        Action<string,int,int,int,int> rect=(c,x,y,w,h)=>{
            using(var b=new SolidBrush(Hex(c)))g.FillRectangle(b,x,y,w,h);
        };
        var rnd=new Random(101);
        for(int i=0;i<45;i++){
            int x=rnd.Next(330,833),y=rnd.Next(6,108);
            rect("869EFE",x,y,2,2);
            if(i%9==0){rect("C6DAFF",x-3,y,8,2);rect("C6DAFF",x,y-3,2,8);}
        }
        for(int j=-8;j<=8;j++){
            int dx=(int)Math.Sqrt(72-j*j)*4;
            rect(j<2?"FFF2CB":"FFD593",671-dx,79+j*4,dx*2,4);
        }
        for(int layer=0;layer<3;layer++){
            for(int x=310;x<850;x+=5){
                double a=(x-310)/530.0;
                int y=160-(int)(a*44)-((int)(a*(35+25*Math.Sin(x*.042+layer*4)+24*Math.Cos(x*.017+layer*3))))+layer*21;
                y=y/5*5;
                if(y<160)rect(new[]{"506BE7","324DB7","1A327E"}[layer],x,y,5,160-y);
            }
        }
        foreach(int x in new[]{510,532,564,752,782,808,832}){
            int y=x<600?145:119;
            for(int j=0;j<4;j++)rect("162B69",x-4-j*4,y-38+j*9,8+j*8,10);
            rect("162B69",x-4,y-6,8,35);
        }
        rect("A6F7E0",600,77,4,70);rect("77EAD0",604,78,36,15);
        rect("77EAD0",604,92,28,6);rect("FFF6DC",596,71,12,8);
        rect("14295E",576,144,62,20);rect("73DACB",576,138,62,6);
    }
}
class Surface : Panel{
    public int Radius=16;
    public bool Banner;
    public Surface(){ DoubleBuffered=true; }
    protected override void OnPaint(PaintEventArgs e){
        Graphics g=e.Graphics; g.SmoothingMode=SmoothingMode.AntiAlias;
        using(var p=Art.Box(new Rectangle(0,0,Width-1,Height-1),Radius)){
            if(Banner){
                using(var b=new LinearGradientBrush(ClientRectangle,Art.Hex("172C69"),Art.Hex("3552C6"),0f))g.FillPath(b,p);
                g.SetClip(p); Art.Scene(g);g.ResetClip();
            }else{
                g.FillPath(Brushes.White,p);
                using(var pen=new Pen(Art.Hex("DFE5F0")))g.DrawPath(pen,p);
            }
        }
        base.OnPaint(e);
    }
}
class ActionButton:Button{
    public bool Primary;
    bool hover;
    public ActionButton(){
        FlatStyle=FlatStyle.Flat;FlatAppearance.BorderSize=0;
        Cursor=Cursors.Hand;DoubleBuffered=true;UseVisualStyleBackColor=false;
    }
    protected override void OnMouseEnter(EventArgs e){hover=true;Invalidate();base.OnMouseEnter(e);}
    protected override void OnMouseLeave(EventArgs e){hover=false;Invalidate();base.OnMouseLeave(e);}
    protected override void OnPaint(PaintEventArgs e){
        e.Graphics.SmoothingMode=SmoothingMode.AntiAlias;
        e.Graphics.Clear(Parent is Surface ? Color.White:Parent.BackColor);
        Art.Fill(e.Graphics,Art.Hex(!Enabled?"E9EDF4":Primary?(hover?"1940CF":"2456EB"):(hover?"DBE6FF":"EEF3FF")),0,0,Width,Height,10);
        TextRenderer.DrawText(e.Graphics,Text,Font,ClientRectangle,Art.Hex(!Enabled?"8390A4":Primary?"FFFFFF":"234FCF"),TextFormatFlags.HorizontalCenter|TextFormatFlags.VerticalCenter);
        if(Focused && ShowFocusCues)ControlPaint.DrawFocusRectangle(e.Graphics,new Rectangle(4,4,Width-8,Height-8));
    }
}
